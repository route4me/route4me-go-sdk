package routing_test

import (
	"context"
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
	"github.com/route4me/route4me-go-sdk/routing"
)

type routeBreaksBody struct {
	io.Reader
	closed int
}

func (body *routeBreaksBody) Close() error { body.closed++; return nil }

type routeBreaksFixture struct {
	host, path, payload string
	body                *routeBreaksBody
	status              int
	calls               int
	err                 error
}

// Every request, including an unexpected one, stays inside this transport.
func (fixture *routeBreaksFixture) RoundTrip(request *http.Request) (*http.Response, error) {
	fixture.calls++
	if fixture.calls != 1 || request.Method != http.MethodPost || request.URL.Scheme != "https" || request.URL.Host != fixture.host || request.URL.EscapedPath() != fixture.path ||
		!reflect.DeepEqual(request.URL.Query(), url.Values{"api_key": {"synthetic +&?key"}}) || request.Header.Get("Accept") != "application/json" ||
		request.Header.Get("Content-Type") != "application/json" || request.Header.Get("Authorization") != "" || request.GetBody != nil {
		return nil, errors.New("unexpected route-breaks request")
	}
	if request.Body == nil {
		return nil, errors.New("missing route-breaks body")
	}
	defer request.Body.Close()
	body, err := io.ReadAll(request.Body)
	if err != nil || string(body) != fixture.payload || request.ContentLength != int64(len(body)) {
		return nil, errors.New("route-breaks JSON changed")
	}
	if fixture.err != nil {
		return nil, fixture.err
	}
	return &http.Response{StatusCode: fixture.status, Body: fixture.body, Request: request, Header: http.Header{"Location": {"https://elsewhere.invalid/do-not-follow"}}}, nil
}

func newRouteBreaksFixture(baseURL, payload, response string) (*routing.V5Service, *routeBreaksFixture) {
	var service *routing.V5Service
	if baseURL == "" {
		service = routing.NewV5Service("synthetic +&?key")
		baseURL = routing.V5BaseURL
	} else {
		service = routing.NewV5ServiceWithOptions("synthetic +&?key", 13*time.Second, baseURL)
	}
	parsed, err := url.Parse(baseURL)
	if err != nil {
		panic(err)
	}
	fixture := &routeBreaksFixture{
		host: parsed.Host, path: parsed.EscapedPath() + "/api/v5.0/route-breaks", payload: payload,
		status: 200, body: &routeBreaksBody{Reader: strings.NewReader(response)},
	}
	service.Client.Client.Transport = fixture
	return service, fixture
}

const emptyRouteBreaksBody = `{"route_id":[],"breaks":[],"replace_existing_breaks":false}`

func TestRouteBreaksRequests(t *testing.T) {
	for _, baseURL := range []string{"", "https://example.invalid/prefix"} {
		for _, kind := range []routing.RouteBreakType{routing.BreakAtApproximateTimeOfDay, routing.BreakAfterElapsedTime, routing.BreakAfterTravelTime, routing.BreakAfterServiceTime, routing.BreakAfterLocations} {
			input := &routing.RouteBreaksRequest{
				RouteIDs: []string{"route +/?", "second", "route +/?"}, ReplaceExistingBreaks: false,
				Breaks: []routing.RouteBreak{{Type: kind, Duration: 0, Params: []int64{9007199254740993, -1, 0}}},
			}
			payload := `{"route_id":["route +/?","second","route +/?"],"breaks":[{"type":"` + string(kind) + `","duration":0,"params":[9007199254740993,-1,0]}],"replace_existing_breaks":false}`
			service, fixture := newRouteBreaksFixture(baseURL, payload, `{"status":true}`)
			client := service.Client.Client
			redirects := 0
			client.CheckRedirect = func(*http.Request, []*http.Request) error { redirects++; return nil }
			policy := reflect.ValueOf(client.CheckRedirect).Pointer()
			before, _ := json.Marshal(input)
			result, err := service.InsertRouteBreaks(input)
			after, _ := json.Marshal(input)
			if err != nil || result == nil || result.Status == nil || !*result.Status || fixture.calls != 1 || fixture.body.closed != 1 || string(before) != string(after) {
				t.Fatalf("request or ownership changed: %v", err)
			}
			wantTimeout := 13 * time.Second
			if baseURL == "" {
				wantTimeout = route4me.DefaultTimeout
			}
			if service.Client.Client != client || client.Transport != fixture || client.Timeout != wantTimeout || reflect.ValueOf(client.CheckRedirect).Pointer() != policy || redirects != 0 {
				t.Fatal("configured client changed")
			}
		}
	}
	for _, input := range []*routing.RouteBreaksRequest{{}, {RouteIDs: []string{}, Breaks: []routing.RouteBreak{}}} {
		service, _ := newRouteBreaksFixture("", emptyRouteBreaksBody, `{"status":false}`)
		before, _ := json.Marshal(input)
		if _, err := service.InsertRouteBreaks(input); err != nil {
			t.Fatal(err)
		}
		after, _ := json.Marshal(input)
		if string(before) != string(after) {
			t.Fatal("nil arrays changed in caller input")
		}
	}
	for _, params := range [][]int64{nil, {}} {
		input := &routing.RouteBreaksRequest{Breaks: []routing.RouteBreak{{Type: routing.BreakAfterLocations, Duration: -1, Params: params}, {Type: routing.BreakAfterTravelTime, Duration: 9007199254740993, Params: []int64{7}}}, ReplaceExistingBreaks: true}
		payload := `{"route_id":[],"breaks":[{"type":"certain_number_of_locations","duration":-1,"params":[]},{"type":"certain_number_of_travel_time","duration":9007199254740993,"params":[7]}],"replace_existing_breaks":true}`
		service, _ := newRouteBreaksFixture("", payload, `{"status":true}`)
		if _, err := service.InsertRouteBreaks(input); err != nil || (input.Breaks[0].Params == nil) != (params == nil) {
			t.Fatalf("break order, integers or nil params changed: %v", err)
		}
	}
}

func TestRouteBreaksResponses(t *testing.T) {
	for _, body := range []string{`{"status":true,"future":{"count":9007199254740993}}`, `{"status":false}`, `{"status":null}`, `{}`} {
		service, fixture := newRouteBreaksFixture("", emptyRouteBreaksBody, body)
		result, err := service.InsertRouteBreaks(&routing.RouteBreaksRequest{})
		if err != nil || result == nil || string(result.Raw) != body || fixture.body.closed != 1 {
			t.Fatal("acknowledgment fields changed")
		}
		if strings.Contains(body, "true") || strings.Contains(body, "false") {
			if result.Status == nil || *result.Status != strings.Contains(body, "true") {
				t.Fatal("status changed")
			}
		} else if result.Status != nil {
			t.Fatal("missing or null status became false")
		}
	}
	for _, body := range []string{"", "null", "[]", "true", "{", "{} {}", `{"status":1}`, `{"status":"true"}`} {
		service, fixture := newRouteBreaksFixture("", emptyRouteBreaksBody, body)
		if result, err := service.InsertRouteBreaks(&routing.RouteBreaksRequest{}); result != nil || err == nil || fixture.body.closed != 1 {
			t.Fatal("invalid acknowledgment accepted or body left open")
		}
	}
}

type routeBreaksReadFailure struct{}

func (routeBreaksReadFailure) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestRouteBreaksErrorsAndRedirects(t *testing.T) {
	for _, status := range []int{201, 202, 204, 302, 307, 308, 404, 406, 500} {
		service, fixture := newRouteBreaksFixture("", emptyRouteBreaksBody, "synthetic error body")
		fixture.status = status
		redirects := 0
		service.Client.Client.CheckRedirect = func(*http.Request, []*http.Request) error { redirects++; return nil }
		result, err := service.InsertRouteBreaks(&routing.RouteBreaksRequest{})
		var httpErr *routing.RouteBreaksHTTPError
		if result != nil || !errors.Is(err, route4me.InvalidStatusCode) || !errors.As(err, &httpErr) || httpErr.StatusCode != status || string(httpErr.Body) != "synthetic error body" || fixture.calls != 1 || fixture.body.closed != 1 || redirects != 0 || strings.Contains(err.Error(), "synthetic") {
			t.Fatal("HTTP error, body closure or redirect behavior changed")
		}
	}
	for _, status := range []int{200, 406} {
		service, fixture := newRouteBreaksFixture("", emptyRouteBreaksBody, "partial")
		fixture.status = status
		fixture.body.Reader = io.MultiReader(fixture.body.Reader, routeBreaksReadFailure{})
		result, err := service.InsertRouteBreaks(&routing.RouteBreaksRequest{})
		if result != nil || !errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, route4me.InvalidStatusCode) || fixture.calls != 1 || fixture.body.closed != 1 {
			t.Fatal("body read error precedence changed")
		}
	}
	service, fixture := newRouteBreaksFixture("", emptyRouteBreaksBody, "")
	fixture.err = context.DeadlineExceeded
	result, err := service.InsertRouteBreaks(&routing.RouteBreaksRequest{})
	var timeout interface{ Timeout() bool }
	if result != nil || !errors.Is(err, context.DeadlineExceeded) || !errors.As(err, &timeout) || !timeout.Timeout() || fixture.calls != 1 || strings.Contains(err.Error(), "api_key") || strings.Contains(err.Error(), "synthetic") {
		t.Fatal("transport cause, timeout or safe error changed")
	}
}

func TestRouteBreaksValidation(t *testing.T) {
	service, fixture := newRouteBreaksFixture("", "", "")
	for _, input := range []*routing.RouteBreaksRequest{nil, {Breaks: []routing.RouteBreak{{}}}, {Breaks: []routing.RouteBreak{{Type: "unknown"}}}} {
		if result, err := service.InsertRouteBreaks(input); result != nil || err == nil {
			t.Fatal("invalid input accepted")
		}
	}
	service.Client.BaseURL = ":invalid-private"
	if _, err := service.InsertRouteBreaks(&routing.RouteBreaksRequest{}); err == nil || strings.Contains(err.Error(), "private") {
		t.Fatal("invalid URL accepted or rendered")
	}
	if fixture.calls != 0 {
		t.Fatal("invalid request reached transport")
	}
}

// Match the Java helpers: one trigger amount for each route, in route order.
// The fixture constructs the public service and handles requests in memory.
func exampleRouteBreakTrigger(kind routing.RouteBreakType) {
	payload := `{"route_id":["synthetic-a","synthetic-b"],"breaks":[{"type":"` + string(kind) + `","duration":30,"params":[10,10]}],"replace_existing_breaks":false}`
	service, _ := newRouteBreaksFixture("", payload, `{"status":true}`)
	result, err := service.InsertRouteBreaks(&routing.RouteBreaksRequest{
		RouteIDs: []string{"synthetic-a", "synthetic-b"},
		Breaks:   []routing.RouteBreak{{Type: kind, Duration: 30, Params: []int64{10, 10}}},
	})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("Acknowledged:", result.Status != nil && *result.Status)
}

func ExampleV5Service_InsertRouteBreaks_afterElapsedTime() {
	exampleRouteBreakTrigger(routing.BreakAfterElapsedTime)
	// Output: Acknowledged: true
}

func ExampleV5Service_InsertRouteBreaks_afterLocations() {
	exampleRouteBreakTrigger(routing.BreakAfterLocations)
	// Output: Acknowledged: true
}

func ExampleV5Service_InsertRouteBreaks_afterServiceTime() {
	exampleRouteBreakTrigger(routing.BreakAfterServiceTime)
	// Output: Acknowledged: true
}

func ExampleV5Service_InsertRouteBreaks_afterTravelTime() {
	exampleRouteBreakTrigger(routing.BreakAfterTravelTime)
	// Output: Acknowledged: true
}

func ExampleV5Service_InsertRouteBreaks() {
	service, _ := newRouteBreaksFixture("", `{"route_id":["synthetic-route"],"breaks":[{"type":"certain_number_of_locations","duration":30,"params":[10]}],"replace_existing_breaks":true}`, `{"status":true}`)
	result, err := service.InsertRouteBreaks(&routing.RouteBreaksRequest{
		RouteIDs: []string{"synthetic-route"}, ReplaceExistingBreaks: true,
		Breaks: []routing.RouteBreak{{Type: routing.BreakAfterLocations, Duration: 30, Params: []int64{10}}},
	})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("Acknowledged:", result.Status != nil && *result.Status)
	// Output: Acknowledged: true
}
