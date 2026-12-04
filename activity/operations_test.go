package activity_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/activity"
	"github.com/route4me/route4me-go-sdk/utils"
)

type operationFixture struct {
	method, path, payload, host string
	query                       url.Values
	status                      int
	headers                     http.Header
	body                        *feedBody
	err                         error
	legacy                      bool
	calls                       int
}

// Every request is handled in memory; unexpected requests never reach a network.
func (fixture *operationFixture) RoundTrip(request *http.Request) (*http.Response, error) {
	fixture.calls++
	if fixture.calls != 1 || request.Method != fixture.method || request.URL.Scheme != "https" || request.URL.Host != fixture.host || request.URL.EscapedPath() != fixture.path || !reflect.DeepEqual(request.URL.Query(), fixture.query) || request.Header.Get("Authorization") != "" || request.Header.Get("x-auth-token") != "" {
		return nil, errors.New("unexpected activity operation request")
	}
	accept := "application/json"
	if fixture.legacy {
		accept = ""
	}
	if request.Header.Get("Accept") != accept || (!fixture.legacy && request.GetBody != nil) {
		return nil, errors.New("unexpected activity headers or replayable body")
	}
	var body []byte
	if request.Body != nil {
		defer request.Body.Close()
		var err error
		body, err = io.ReadAll(request.Body)
		if err != nil {
			return nil, err
		}
	}
	if request.ContentLength != int64(len(body)) {
		return nil, errors.New("activity body length changed")
	}
	if fixture.payload == "" {
		if len(body) != 0 || request.Header.Get("Content-Type") != "" {
			return nil, errors.New("unexpected activity read body")
		}
	} else {
		var got, want map[string]string
		if request.Header.Get("Content-Type") != "application/json" || json.Unmarshal(body, &got) != nil || json.Unmarshal([]byte(fixture.payload), &want) != nil || !reflect.DeepEqual(got, want) {
			return nil, errors.New("activity JSON fields changed")
		}
	}
	if fixture.err != nil {
		return nil, fixture.err
	}
	return &http.Response{StatusCode: fixture.status, Header: fixture.headers, Body: fixture.body, Request: request}, nil
}

func newOperationFixture(method, path, payload, response string) (*activity.OAService, *operationFixture) {
	fixture := &operationFixture{
		method: method, path: "/prefix" + path, payload: payload, host: "example.invalid",
		query: url.Values{"api_key": {"synthetic +&key"}}, status: http.StatusOK,
		headers: http.Header{"Content-Type": {"application/json"}}, body: &feedBody{Reader: strings.NewReader(response)},
	}
	service := activity.NewOAServiceWithOptions("synthetic +&key", 13*time.Second, "https://example.invalid/prefix")
	service.Client.Client.Transport = fixture
	return service, fixture
}

func TestActivityOperationsOA(t *testing.T) {
	defaults := activity.NewOAService("synthetic")
	if defaults.Client.BaseURL != activity.OABaseURL || defaults.Client.Client.Timeout != route4me.DefaultTimeout || defaults.Client.APIKey != "synthetic" {
		t.Fatal("OA constructor defaults changed")
	}
	zero, large, negative, empty, hidden := int64(0), int64(9007199254740993), int64(-1), "", false
	activityType, shownHidden := "synthetic +&?type", true
	for _, tc := range []struct {
		query *activity.OAFeedQuery
		want  url.Values
	}{
		{nil, nil}, {&activity.OAFeedQuery{}, nil},
		{&activity.OAFeedQuery{FromTS: &zero, TrimTS: &large, Offset: &negative, Limit: &zero, Type: &empty, Hidden: &hidden}, url.Values{"from_ts": {"0"}, "trim_ts": {"9007199254740993"}, "offset": {"-1"}, "limit": {"0"}, "type": {""}, "hidden": {"false"}}},
		{&activity.OAFeedQuery{Type: &activityType, Hidden: &shownHidden}, url.Values{"type": {"synthetic +&?type"}, "hidden": {"true"}}},
	} {
		const response = `{"data":[{"event_id":"synthetic-event","member_id":9007199254740993,"route_destination_id":null,"hidden":false,"future_field":{"exact":"9007199254740995"}}],"metadata":{"from_ts":0,"trim_ts":9007199254740993,"total":17,"offset":0,"limit":1}}`
		service, fixture := newOperationFixture(http.MethodGet, "/api/v1/feed/all", "", response)
		for key, value := range tc.want {
			fixture.query[key] = value
		}
		before, _ := json.Marshal(tc.query)
		client, httpClient := service.Client, service.Client.Client
		result, err := service.GetFeed(tc.query)
		after, _ := json.Marshal(tc.query)
		if err != nil || result == nil || result.StatusCode != 200 || string(result.Body) != response || result.Header.Get("Content-Type") != "application/json" || fixture.calls != 1 || !fixture.body.closed || string(before) != string(after) {
			t.Fatal("OA page, filters, ownership or closure changed")
		}
		result.Header.Set("Content-Type", "changed")
		if fixture.headers.Get("Content-Type") != "application/json" || service.Client != client || client.Client != httpClient || httpClient.Transport != fixture || httpClient.Timeout != 13*time.Second || client.BaseURL != "https://example.invalid/prefix" || client.APIKey != "synthetic +&key" {
			t.Fatal("OA client or response header ownership changed")
		}
	}
	for _, hide := range []*bool{nil, &hidden, func() *bool { value := true; return &value }()} {
		id := "event/../ +?%雪"
		const response = `{"data":{"event_id":"synthetic-event","hidden":true},"metadata":{"type_list":"synthetic"}}`
		service, fixture := newOperationFixture(http.MethodGet, "/api/v1/feed/event/"+url.PathEscape(id), "", response)
		var result *activity.RawResponse
		var err error
		if hide == nil {
			result, err = service.GetEvent(id)
		} else {
			fixture.query.Set("hide", fmt.Sprint(*hide))
			result, err = service.SetEventHidden(id, *hide)
		}
		if err != nil || result == nil || string(result.Body) != response || fixture.calls != 1 || !fixture.body.closed {
			t.Fatal("OA event identity, hide flag or response changed")
		}
	}
	for _, status := range []int{200, 201, 202, 204} {
		for _, body := range []string{"", "opaque\x00\n", `{"data":null,"metadata":{}}`} {
			service, fixture := newOperationFixture(http.MethodGet, "/api/v1/feed/event/event", "", body)
			fixture.status = status
			result, err := service.GetEvent("event")
			if err != nil || result == nil || result.StatusCode != status || string(result.Body) != body || !fixture.body.closed {
				t.Fatal("OA raw HTTP response changed")
			}
		}
	}
}

func TestActivityOperationsLog(t *testing.T) {
	for _, params := range []*activity.CustomActivityParams{{RouteID: "route +/?&雪", Type: activity.UserMessage, Message: "Synthetic \"message\"\n<&>"}, {}} {
		body, _ := json.Marshal(map[string]string{"route_id": params.RouteID, "activity_type": string(params.Type), "activity_message": params.Message})
		oa, fixture := newOperationFixture(http.MethodPost, "/api.v4/activity_feed.php", string(body), `{"status":true}`)
		before := *params
		if err := (&activity.Service{Client: oa.Client}).LogCustomActivity(params); err != nil || *params != before || fixture.calls != 1 || !fixture.body.closed {
			t.Fatal("canonical activity fields or success acknowledgment changed")
		}
	}
	for _, body := range []string{`{"status":false}`, `{}`, `null`, `{`, `{"status":"true"}`} {
		oa, fixture := newOperationFixture(http.MethodPost, "/api.v4/activity_feed.php", `{"route_id":"","activity_type":"","activity_message":""}`, body)
		err := (&activity.Service{Client: oa.Client}).LogCustomActivity(&activity.CustomActivityParams{})
		if err == nil || !fixture.body.closed || fixture.calls != 1 {
			t.Fatal("invalid activity acknowledgment accepted")
		}
		if (body == `{"status":false}` || body == `{}` || body == `null`) && !errors.Is(err, utils.ErrOperationFailed) {
			t.Fatal("failed activity status lost")
		}
	}
	oa, fixture := newOperationFixture(http.MethodPost, "/api.v4/activity_feed.php", `{"route_id":"","activity_type":"","activity_message":""}`, `{"status":true}`)
	fixture.status = http.StatusCreated
	if err := (&activity.Service{Client: oa.Client}).LogCustomActivity(&activity.CustomActivityParams{}); !errors.Is(err, route4me.InvalidStatusCode) {
		t.Fatal("canonical activity accepted a non-200 status")
	}
}

func TestActivityOperationsErrors(t *testing.T) {
	cause := errors.New("synthetic transport detail")
	for _, operation := range []string{"event", "hide", "log"} {
		for _, failure := range []string{"transport", "read", "http-read", "400", "302", "307", "308"} {
			t.Run(operation+"/"+failure, func(t *testing.T) {
				service, fixture := newOperationFixture(http.MethodGet, "/api/v1/feed/event/event", "", "partial")
				if operation == "hide" {
					fixture.query.Set("hide", "true")
				} else if operation == "log" {
					fixture.method, fixture.path, fixture.payload = http.MethodPost, "/prefix/api.v4/activity_feed.php", `{"route_id":"","activity_type":"","activity_message":""}`
				}
				switch failure {
				case "transport":
					fixture.err = cause
				case "400", "http-read":
					fixture.status = http.StatusBadRequest
				case "302":
					fixture.status = http.StatusFound
				case "307":
					fixture.status = http.StatusTemporaryRedirect
				case "308":
					fixture.status = http.StatusPermanentRedirect
				}
				if failure == "read" || failure == "http-read" {
					fixture.body.Reader = io.MultiReader(strings.NewReader("partial"), feedReadError{})
				}
				fixture.headers.Set("Location", "https://elsewhere.invalid/activity")
				redirects := 0
				policy := errors.New("original redirect policy")
				service.Client.Client.CheckRedirect = func(*http.Request, []*http.Request) error { redirects++; return policy }
				var result *activity.RawResponse
				var err error
				switch operation {
				case "event":
					result, err = service.GetEvent("event")
				case "hide":
					result, err = service.SetEventHidden("event", true)
				case "log":
					err = (&activity.Service{Client: service.Client}).LogCustomActivity(&activity.CustomActivityParams{})
				}
				if err == nil || fixture.calls != 1 || redirects != 0 || (failure != "transport" && !fixture.body.closed) || service.Client.Client.CheckRedirect(nil, nil) != policy || redirects != 1 {
					t.Fatal("activity error, closure or redirect policy changed")
				}
				if failure == "transport" {
					var urlErr *url.Error
					if !errors.Is(err, cause) || !errors.As(err, &urlErr) || strings.Contains(err.Error(), "api_key") || strings.Contains(err.Error(), "synthetic") {
						t.Fatal("activity transport cause lost or request URL rendered")
					}
				} else {
					if operation != "log" && (result == nil || result.StatusCode != fixture.status || string(result.Body) != "partial" || result.Header.Get("Location") != "https://elsewhere.invalid/activity") {
						t.Fatal("OA failure response lost")
					}
					if failure == "read" || failure == "http-read" {
						if !errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, route4me.InvalidStatusCode) {
							t.Fatal("activity read error precedence changed")
						}
					} else {
						var httpErr *activity.OperationHTTPError
						if !errors.Is(err, route4me.InvalidStatusCode) || !errors.As(err, &httpErr) || httpErr.StatusCode != fixture.status || strings.Contains(err.Error(), "partial") {
							t.Fatal("activity HTTP error changed")
						}
					}
				}
			})
		}
	}
}

func TestActivityOperationsInvalidInput(t *testing.T) {
	service, fixture := newOperationFixture(http.MethodGet, "", "", "")
	for _, id := range []string{"", ".", ".."} {
		if result, err := service.GetEvent(id); err == nil || result != nil {
			t.Fatal("invalid OA event ID accepted")
		}
		if result, err := service.SetEventHidden(id, true); err == nil || result != nil {
			t.Fatal("invalid OA hide event ID accepted")
		}
	}
	if err := (&activity.Service{Client: service.Client}).LogCustomActivity(nil); err == nil {
		t.Fatal("nil custom activity accepted")
	}
	service.Client.APIKey = ""
	for _, call := range []func() (*activity.RawResponse, error){
		func() (*activity.RawResponse, error) { return service.GetFeed(nil) },
		func() (*activity.RawResponse, error) { return service.GetEvent("event") },
		func() (*activity.RawResponse, error) { return service.SetEventHidden("event", true) },
	} {
		if result, err := call(); err == nil || result != nil {
			t.Fatal("unauthenticated OA request accepted")
		}
	}
	if err := (&activity.Service{Client: service.Client}).LogCustomActivity(&activity.CustomActivityParams{}); err == nil {
		t.Fatal("unauthenticated canonical log accepted")
	}
	service.Client.APIKey = "synthetic +&key"
	service.Client.BaseURL = ":invalid"
	if result, err := service.GetEvent("event"); err == nil || result != nil || strings.Contains(err.Error(), ":invalid") {
		t.Fatal("invalid URL accepted or rendered")
	}
	if fixture.calls != 0 {
		t.Fatal("invalid activity input reached transport")
	}
}

func TestActivityOperationsLegacyLog(t *testing.T) {
	_, fixture := newOperationFixture(http.MethodPost, "/api.v4/activity_feed.php", `{"activity_type":"user_message","activity_message":"Synthetic legacy message","route_destination_id":"legacy-destination"}`, `{"status":true}`)
	fixture.host, fixture.path, fixture.legacy = "www.route4me.com", "/api.v4/activity_feed.php", true
	fixture.query.Set("format", "json")
	client := route4me.NewClient("synthetic +&key")
	client.Client.Transport = fixture
	if err := (&activity.Service{Client: client}).Log("Synthetic legacy message", "legacy-destination"); err != nil || fixture.calls != 1 || !fixture.body.closed || client.BaseURL != route4me.BaseURL {
		t.Fatal("legacy Log fields, endpoint or default host changed")
	}
}

func ExampleService_LogCustomActivity() {
	// Select the canonical host; the strict transport makes this example offline.
	_, fixture := newOperationFixture(http.MethodPost, "/api.v4/activity_feed.php", `{"route_id":"synthetic-route","activity_type":"user_message","activity_message":"Synthetic dispatch update"}`, `{"status":true}`)
	client := route4me.NewClientWithOptions("synthetic +&key", 10*time.Second, "https://api.route4me.com")
	fixture.host, fixture.path = "api.route4me.com", "/api.v4/activity_feed.php"
	client.Client.Transport = fixture
	service := &activity.Service{Client: client}
	if err := service.LogCustomActivity(&activity.CustomActivityParams{RouteID: "synthetic-route", Type: activity.UserMessage, Message: "Synthetic dispatch update"}); err != nil {
		fmt.Println("Log failed:", err)
		return
	}
	fmt.Println("Custom route activity acknowledged")
	// Output: Custom route activity acknowledged
}

func ExampleOAService_GetFeed() {
	service, _ := newOperationFixture(http.MethodGet, "/api/v1/feed/all", "", `{"data":[{"event_id":"synthetic-event"}],"metadata":{"total":1}}`)
	result, err := service.GetFeed(nil)
	if err != nil {
		fmt.Println("Feed request failed:", err)
		return
	}
	// Retain the raw body for application processing; it can contain credentials.
	fmt.Printf("Feed response: HTTP %d\n", result.StatusCode)
	// Output: Feed response: HTTP 200
}

func ExampleOAService_GetEvent() {
	service, _ := newOperationFixture(http.MethodGet, "/api/v1/feed/event/synthetic-event", "", `{"data":{"event_id":"synthetic-event"},"metadata":{}}`)
	result, err := service.GetEvent("synthetic-event")
	if err != nil {
		fmt.Println("Event request failed:", err)
		return
	}
	fmt.Printf("Event response: HTTP %d\n", result.StatusCode)
	// Output: Event response: HTTP 200
}

func ExampleOAService_SetEventHidden() {
	service, fixture := newOperationFixture(http.MethodGet, "/api/v1/feed/event/synthetic-event", "", `{"data":{"event_id":"synthetic-event","hidden":true},"metadata":{}}`)
	fixture.query.Set("hide", "true")
	result, err := service.SetEventHidden("synthetic-event", true)
	if err != nil {
		fmt.Println("Hide request failed:", err)
		return
	}
	fmt.Printf("Visibility response: HTTP %d\n", result.StatusCode)
	// Output: Visibility response: HTTP 200
}
