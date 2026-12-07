package routing_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/routing"
	"github.com/route4me/route4me-go-sdk/utils"
)

type legacyRouteMutationBody struct {
	io.Reader
	closed int
}

func (body *legacyRouteMutationBody) Close() error {
	body.closed++
	return nil
}

type legacyRouteMutationFixture struct {
	move    bool
	form    url.Values
	payload string
	status  int
	calls   int
	body    *legacyRouteMutationBody
	failure error
}

func (fixture *legacyRouteMutationFixture) RoundTrip(request *http.Request) (*http.Response, error) {
	fixture.calls++
	if request.Body != nil {
		defer request.Body.Close()
	}
	method, path := http.MethodDelete, "/api.v4/optimization_problem.php"
	if fixture.move {
		method, path = http.MethodPost, "/actions/route/move_route_destination.php"
	}
	if fixture.calls != 1 || request.Method != method || request.URL.Scheme != "https" || request.URL.Host != "legacy.invalid" || request.URL.Path != path || request.URL.Fragment != "" || request.Header.Get("Authorization") != "" || request.Body == nil ||
		!reflect.DeepEqual(request.URL.Query(), url.Values{"api_key": {"synthetic +&key"}, "format": {"json"}}) {
		return nil, errors.New("unexpected synthetic legacy mutation request")
	}
	if fixture.move {
		media, params, err := mime.ParseMediaType(request.Header.Get("Content-Type"))
		if err != nil || media != "multipart/form-data" || params["boundary"] == "" {
			return nil, errors.New("unexpected synthetic move content type")
		}
		reader := multipart.NewReader(request.Body, params["boundary"])
		fields := url.Values{}
		for {
			part, err := reader.NextPart()
			if err == io.EOF {
				break
			}
			if err != nil {
				return nil, err
			}
			data, err := io.ReadAll(part)
			part.Close()
			if err != nil || part.FileName() != "" {
				return nil, errors.New("unexpected synthetic move part")
			}
			fields.Add(part.FormName(), string(data))
		}
		if !reflect.DeepEqual(fields, fixture.form) {
			return nil, errors.New("unexpected synthetic move form fields")
		}
	} else {
		data, err := io.ReadAll(request.Body)
		if err != nil || request.Header.Get("Content-Type") != "application/json" || string(data) != fixture.payload+"\n" || request.ContentLength != int64(len(data)) {
			return nil, errors.New("unexpected synthetic bulk deletion JSON")
		}
	}
	if fixture.failure != nil {
		return nil, fixture.failure
	}
	return &http.Response{StatusCode: fixture.status, Header: http.Header{"Content-Type": {"application/json"}}, Body: fixture.body, Request: request}, nil
}

func newLegacyRouteMutationFixture(move bool, form url.Values, payload, response string) (*routing.Service, *legacyRouteMutationFixture) {
	fixture := &legacyRouteMutationFixture{move: move, form: form, payload: payload, status: http.StatusOK, body: &legacyRouteMutationBody{Reader: strings.NewReader(response)}}
	client := route4me.NewClientWithOptions("synthetic +&key", route4me.DefaultTimeout, "https://legacy.invalid")
	client.Client.Transport = fixture
	return &routing.Service{Client: client}, fixture
}

func callLegacyRouteMutation(service *routing.Service, move bool) error {
	if move {
		return service.MoveDestinationToRoute(&routing.DestinationMoveRequest{ToRouteID: "route", RouteDestinationID: "destination", AfterDestinationID: "after"})
	}
	return service.DeleteOptimizations("first", "second")
}

func legacyMutationFixtureForCase(move bool, response string) (*routing.Service, *legacyRouteMutationFixture) {
	return newLegacyRouteMutationFixture(move, url.Values{"to_route_id": {"route"}, "route_destination_id": {"destination"}, "after_destination_id": {"after"}}, `{"optimization_problem_ids":["first","second"]}`, response)
}

func TestLegacyRouteMutationRequests(t *testing.T) {
	query := routing.DestinationMoveRequest{ToRouteID: "route +&?雪", RouteDestinationID: "destination/=", AfterDestinationID: "after\"+"}
	before := query
	service, fixture := newLegacyRouteMutationFixture(true, url.Values{"to_route_id": {query.ToRouteID}, "route_destination_id": {query.RouteDestinationID}, "after_destination_id": {query.AfterDestinationID}}, "", `{"success":true,"error":""}`)
	if err := service.MoveDestinationToRoute(&query); err != nil || fixture.calls != 1 || fixture.body.closed != 1 || query != before {
		t.Fatal("move request, parsed success or ownership changed", err)
	}
	for _, tc := range []struct {
		ids     []string
		payload string
	}{
		{nil, `{"optimization_problem_ids":null}`},
		{[]string{}, `{"optimization_problem_ids":[]}`},
		{[]string{"second", "first", "second", "", " +&雪 "}, `{"optimization_problem_ids":["second","first","second",""," +\u0026雪 "]}`},
	} {
		service, fixture = newLegacyRouteMutationFixture(false, nil, tc.payload, `{"deleted":true,"optimization_problem_ids":["synthetic"]}`)
		before := append([]string{}, tc.ids...)
		if err := service.DeleteOptimizations(tc.ids...); err != nil || fixture.calls != 1 || fixture.body.closed != 1 || !reflect.DeepEqual(append([]string{}, tc.ids...), before) {
			t.Fatal("bulk deletion request or ownership changed", err)
		}
	}
}

func TestLegacyRouteMutationMoveResponses(t *testing.T) {
	for _, tc := range []struct {
		body string
		kind string
	}{
		{`{"success":true,"error":"ignored"}`, "success"},
		{`{"success":false,"error":"synthetic rejection"}`, "operation"},
		{`{}`, "operation"},
		{`null`, "operation"},
		{`{"success":null}`, "operation"},
		{"", "syntax"},
		{" ", "syntax"},
		{`{`, "syntax"},
		{`{"success":true} {}`, "syntax"},
		{`{"success":"true"}`, "type"},
		{`[]`, "type"},
	} {
		t.Run(tc.kind+"/"+tc.body, func(t *testing.T) {
			service, fixture := legacyMutationFixtureForCase(true, tc.body)
			err := callLegacyRouteMutation(service, true)
			var syntax *json.SyntaxError
			var fieldType *json.UnmarshalTypeError
			switch tc.kind {
			case "success":
				if err != nil {
					t.Fatal("successful move was rejected", err)
				}
			case "operation":
				if err != utils.ErrOperationFailed {
					t.Fatal("false/missing success contract changed", err)
				}
			case "syntax":
				if !errors.As(err, &syntax) {
					t.Fatal("move JSON syntax error changed", err)
				}
			case "type":
				if !errors.As(err, &fieldType) {
					t.Fatal("move JSON field type error changed", err)
				}
			}
			if fixture.calls != 1 || fixture.body.closed != 1 {
				t.Fatal("move request count or response closure changed")
			}
		})
	}
}

func TestLegacyRouteMutationDeleteResponses(t *testing.T) {
	// DeleteOptimizations deliberately passes no output to Client.Do: successful
	// HTTP bodies are read/closed but neither decoded nor treated as acknowledgments.
	for _, body := range []string{`{"deleted":true}`, `{"deleted":false}`, `{"errors":["synthetic rejection"]}`, `null`, `[]`, "", " ", `{`, `{"deleted":true} {}`} {
		service, fixture := legacyMutationFixtureForCase(false, body)
		if err := callLegacyRouteMutation(service, false); err != nil || fixture.calls != 1 || fixture.body.closed != 1 {
			t.Fatal("bulk deletion unexpectedly decoded a successful body", err)
		}
	}
}

type legacyRouteMutationReadFailure struct{}

func (legacyRouteMutationReadFailure) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestLegacyRouteMutationFailures(t *testing.T) {
	for _, move := range []bool{false, true} {
		for _, status := range []int{201, 204, 400, 404, 500} {
			for _, body := range []string{"", `{`, `{"success":true}`, `{"errors":[]}`, `{"errors":true}`, `{"errors":["first","second"]}`} {
				service, fixture := legacyMutationFixtureForCase(move, body)
				fixture.status = status
				err := callLegacyRouteMutation(service, move)
				if body == `{"errors":["first","second"]}` {
					if err == nil || err.Error() != "first,second" || errors.Is(err, route4me.InvalidStatusCode) {
						t.Fatal("structured status error changed", err)
					}
				} else if err != route4me.InvalidStatusCode {
					t.Fatal("rejected status contract changed", err)
				}
				if fixture.calls != 1 || fixture.body.closed != 1 {
					t.Fatal("status failure count or closure changed")
				}
			}
		}
		service, fixture := legacyMutationFixtureForCase(move, `{"success":true}`)
		fixture.body.Reader = io.MultiReader(fixture.body.Reader, legacyRouteMutationReadFailure{})
		if err := callLegacyRouteMutation(service, move); !errors.Is(err, io.ErrUnexpectedEOF) || fixture.calls != 1 || fixture.body.closed != 1 {
			t.Fatal("successful status body read error changed", err)
		}
		// Legacy DoNoDecode masks non-200 read failures before parsing any partial
		// errors array. These tests pin that behavior without changing the client.
		for _, body := range []string{`{"errors":["partial error"]}`, `{"errors":[]}`, `{"errors":`} {
			service, fixture := legacyMutationFixtureForCase(move, body)
			fixture.status = http.StatusBadRequest
			fixture.body.Reader = io.MultiReader(fixture.body.Reader, legacyRouteMutationReadFailure{})
			err := callLegacyRouteMutation(service, move)
			if body == `{"errors":["partial error"]}` {
				if err == nil || err.Error() != "partial error" || errors.Is(err, route4me.InvalidStatusCode) {
					t.Fatal("legacy partial status error changed", err)
				}
			} else if err != route4me.InvalidStatusCode {
				t.Fatal("legacy non-200 read-error masking changed", err)
			}
			if errors.Is(err, io.ErrUnexpectedEOF) || fixture.calls != 1 || fixture.body.closed != 1 {
				t.Fatal("legacy partial response count, closure or error contract changed")
			}
		}
		// Neither legacy method exposes a context parameter. Cancellation returned
		// by the configured transport still propagates through the public method.
		for _, failure := range []error{context.Canceled, context.DeadlineExceeded, errors.New("synthetic transport failure")} {
			service, fixture := legacyMutationFixtureForCase(move, "")
			fixture.failure = failure
			err := callLegacyRouteMutation(service, move)
			if !errors.Is(err, failure) || fixture.calls != 1 || fixture.body.closed != 0 {
				t.Fatal("transport cancellation/error contract changed", err)
			}
		}
	}
}
