package routing_test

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
	"github.com/route4me/route4me-go-sdk/routing"
)

type statusMutationFixture struct {
	calls   int
	request *http.Request
	body    *routeStatusBody
	header  http.Header
}

func newStatusMutationFixture(baseURL, method, path, payload, response string, query url.Values, status int) (*routing.RouteStatusService, *statusMutationFixture) {
	const apiKey = "synthetic +&? key"
	service := routing.NewRouteStatusService(apiKey)
	if baseURL == "" {
		baseURL = "https://wh.route4me.com/modules"
	} else {
		service = routing.NewRouteStatusServiceWithOptions(apiKey, 7*time.Second, baseURL)
	}
	expected, err := url.Parse(baseURL)
	if err != nil {
		panic(err)
	}
	wantQuery := url.Values{"api_key": {apiKey}}
	for key, values := range query {
		wantQuery[key] = append([]string(nil), values...)
	}
	fixture := &statusMutationFixture{body: &routeStatusBody{Reader: strings.NewReader(response)}, header: http.Header{}}
	service.Client.Client.Transport = calendarTransport(func(request *http.Request) (*http.Response, error) {
		fixture.calls++
		fixture.request = request
		if fixture.calls != 1 || request.Method != method || request.URL.Scheme != expected.Scheme || request.URL.Host != expected.Host || request.URL.EscapedPath() != expected.EscapedPath()+path ||
			!reflect.DeepEqual(request.URL.Query(), wantQuery) || request.Header.Get("Accept") != "application/json" {
			return nil, errors.New("unexpected route-status mutation request")
		}
		var sent []byte
		if request.Body != nil {
			defer request.Body.Close()
			var err error
			sent, err = io.ReadAll(request.Body)
			if err != nil {
				return nil, err
			}
		}
		wantContentType := "application/json"
		if payload == "" {
			wantContentType = ""
		}
		if string(sent) != payload || request.Header.Get("Content-Type") != wantContentType {
			return nil, errors.New("unexpected route-status mutation body")
		}
		return &http.Response{StatusCode: status, Body: fixture.body, Header: fixture.header}, nil
	})
	return service, fixture
}

func TestRouteStatusMutationsRequests(t *testing.T) {
	const payload = " {\"status\":\"Started\",\"lat\":0.1234567890123456789,\"lng\":0,\"event_timestamp\":0,\"reason\":\"\",\"reason_code\":null} \n"
	for _, baseURL := range []string{"", "https://example.invalid/custom"} {
		for _, deviceID := range []*string{nil, new(string), func() *string { value := "device +&?/"; return &value }()} {
			query := url.Values{}
			if deviceID != nil {
				query.Set("device_id", *deviceID)
			}
			service, fixture := newStatusMutationFixture(baseURL, http.MethodPost, "/api/v5.0/route-status/route%20%2F+%3F%23", payload, `{}`, query, 200)
			client, transport, timeout := service.Client.Client, service.Client.Client.Transport, service.Client.Client.Timeout
			params := json.RawMessage(payload)
			result, err := service.Update("route /+?#", params, &routing.RouteStatusUpdateOptions{DeviceID: deviceID})
			if err != nil || result == nil || fixture.calls != 1 || !fixture.body.closed || string(params) != payload || service.Client.Client != client || client.Timeout != timeout || reflect.ValueOf(client.Transport).Pointer() != reflect.ValueOf(transport).Pointer() {
				t.Fatalf("update request changed: %v", err)
			}
			params[0] = '!'
			retained, err := fixture.request.GetBody()
			if err != nil {
				t.Fatal(err)
			}
			body, err := io.ReadAll(retained)
			retained.Close()
			if err != nil || string(body) != payload {
				t.Fatal("update body shares caller storage")
			}
		}
		service, fixture := newStatusMutationFixture(baseURL, http.MethodGet, "/api/v5.0/route-status/route%20%2F+%3F%23/rollback", "", `{}`, nil, 200)
		if result, err := service.Rollback("route /+?#"); err != nil || result == nil || fixture.calls != 1 || !fixture.body.closed {
			t.Fatalf("rollback request changed: %v", err)
		}
		ids := []string{"second", "first", "second", "route +&?"}
		service, fixture = newStatusMutationFixture(baseURL, http.MethodPost, "/api/v5.0/route-status/planned", `{"route_ids":["second","first","second","route +\u0026?"]}`, `{"data":[]}`, nil, 200)
		before := append([]string(nil), ids...)
		if result, err := service.SetPlanned(ids); err != nil || result == nil || len(result) != 0 || fixture.calls != 1 || !fixture.body.closed || !reflect.DeepEqual(ids, before) {
			t.Fatalf("planned request changed: %v", err)
		}
	}
}

func TestRouteStatusMutationsResponses(t *testing.T) {
	const response = `{"route_id":"route","optimization_problem_id":"optimization","status":"FutureStatus","lat":0.1234567890123456789,"lng":0,"planned_at":0,"started_at":9007199254740993,"paused_at":null,"completed_at":null}`
	for _, status := range []int{200, 201, 202} {
		for _, rollback := range []bool{false, true} {
			method, path, payload := http.MethodPost, "/api/v5.0/route-status/route", `{}`
			if rollback {
				method, path, payload = http.MethodGet, path+"/rollback", ""
			}
			service, fixture := newStatusMutationFixture("", method, path, payload, response, nil, status)
			var result *routing.RouteStatus
			var err error
			if rollback {
				result, err = service.Rollback("route")
			} else {
				result, err = service.Update("route", json.RawMessage(`{}`), nil)
			}
			if err != nil || result == nil || result.RouteID != "route" || result.OptimizationProblemID != "optimization" || result.Status != "FutureStatus" || result.Latitude == nil || result.Latitude.String() != "0.1234567890123456789" || result.Longitude == nil || result.Longitude.String() != "0" || result.PlannedAt == nil || *result.PlannedAt != 0 || result.StartedAt == nil || *result.StartedAt != 9007199254740993 || result.PausedAt != nil || result.CompletedAt != nil || !fixture.body.closed {
				t.Fatalf("status response changed: %v", err)
			}
		}
		service, fixture := newStatusMutationFixture("", http.MethodPost, "/api/v5.0/route-status/planned", `{"route_ids":["first","second"]}`, `{"data":[{"route_id":"second","status":"Planned","lat":0,"lng":null,"planned_at":0},{"route_id":"first","status":"Planned"}]}`, nil, status)
		result, err := service.SetPlanned([]string{"first", "second"})
		if err != nil || len(result) != 2 || result[0].RouteID != "second" || result[1].RouteID != "first" || result[0].Latitude == nil || result[0].Latitude.String() != "0" || result[0].Longitude != nil || result[0].PlannedAt == nil || *result[0].PlannedAt != 0 || !fixture.body.closed {
			t.Fatalf("planned response changed: %v", err)
		}
	}
	for _, response := range []string{`{}`, `{"data":null}`, `{"data":[]}`} {
		service, _ := newStatusMutationFixture("", http.MethodPost, "/api/v5.0/route-status/planned", `{"route_ids":["route"]}`, response, nil, 200)
		result, err := service.SetPlanned([]string{"route"})
		if err != nil || len(result) != 0 || (result != nil) != (response == `{"data":[]}`) {
			t.Fatal("missing/null/empty data representation changed")
		}
	}
}

var statusMutationRequests = []struct{ name, method, path, payload string }{
	{"update", http.MethodPost, "/api/v5.0/route-status/route", `{}`},
	{"rollback", http.MethodGet, "/api/v5.0/route-status/route/rollback", ""},
	{"planned", http.MethodPost, "/api/v5.0/route-status/planned", `{"route_ids":["route"]}`},
}

func invokeStatusMutation(service *routing.RouteStatusService, operation string) (bool, error) {
	switch operation {
	case "update":
		result, err := service.Update("route", json.RawMessage(`{}`), nil)
		return result == nil, err
	case "rollback":
		result, err := service.Rollback("route")
		return result == nil, err
	default:
		result, err := service.SetPlanned([]string{"route"})
		return result == nil, err
	}
}

func TestRouteStatusMutationsErrors(t *testing.T) {
	for _, operation := range statusMutationRequests {
		for _, tc := range []struct {
			response string
			status   int
		}{
			{`{`, 200}, {`null`, 200}, {`[]`, 200}, {`true`, 200}, {`{} {}`, 200}, {"", 204}, {`{"errors":["synthetic-secret"]}`, 400}, {"synthetic-secret", 500},
		} {
			service, fixture := newStatusMutationFixture("", operation.method, operation.path, operation.payload, tc.response, nil, tc.status)
			nilResult, err := invokeStatusMutation(service, operation.name)
			if !nilResult || err == nil || fixture.calls != 1 || !fixture.body.closed || strings.Contains(err.Error(), "synthetic-secret") {
				t.Fatalf("%s response error changed: %v", operation.name, err)
			}
			if tc.status >= 400 {
				var statusErr *routing.RouteStatusHTTPError
				if !errors.Is(err, route4me.InvalidStatusCode) || !errors.As(err, &statusErr) || statusErr.StatusCode != tc.status || string(statusErr.Body) != tc.response {
					t.Fatal("HTTP status/body not retained")
				}
			}
		}
		for _, status := range []int{200, 500} {
			service, fixture := newStatusMutationFixture("", operation.method, operation.path, operation.payload, "partial", nil, status)
			readErr := errors.New("synthetic-secret")
			fixture.body.Reader = io.MultiReader(fixture.body.Reader, routeExportFailureReader{readErr})
			if nilResult, err := invokeStatusMutation(service, operation.name); !nilResult || !errors.Is(err, readErr) || !fixture.body.closed || strings.Contains(err.Error(), "synthetic-secret") {
				t.Fatal("read error not preserved safely")
			}
		}
		service := routing.NewRouteStatusService("synthetic-secret")
		calls := 0
		service.Client.Client.Transport = calendarTransport(func(*http.Request) (*http.Response, error) { calls++; return nil, routeExportTimeout{} })
		nilResult, err := invokeStatusMutation(service, operation.name)
		var timeout interface{ Timeout() bool }
		if !nilResult || !errors.Is(err, routeExportTimeout{}) || !errors.As(err, &timeout) || !timeout.Timeout() || calls != 1 || strings.Contains(err.Error(), "synthetic-secret") {
			t.Fatal("transport failure not preserved safely")
		}
	}
}

func TestRouteStatusMutationsValidationAndRedirects(t *testing.T) {
	service := routing.NewRouteStatusService("synthetic-key")
	calls := 0
	service.Client.Client.Transport = calendarTransport(func(*http.Request) (*http.Response, error) { calls++; return nil, errors.New("unexpected request") })
	for _, routeID := range []string{"", ".", ".."} {
		if result, err := service.Update(routeID, json.RawMessage(`{}`), nil); result != nil || err == nil {
			t.Fatal("invalid update route ID accepted")
		}
		if result, err := service.Rollback(routeID); result != nil || err == nil {
			t.Fatal("invalid rollback route ID accepted")
		}
	}
	for _, params := range []json.RawMessage{nil, []byte(`null`), []byte(`[]`), []byte(`{`), []byte("\u00a0{}\u00a0")} {
		if result, err := service.Update("route", params, nil); result != nil || err == nil {
			t.Fatal("invalid update body accepted")
		}
	}
	for _, ids := range [][]string{nil, {}} {
		if result, err := service.SetPlanned(ids); result != nil || err == nil {
			t.Fatal("empty route IDs accepted")
		}
	}
	if calls != 0 {
		t.Fatal("invalid input reached transport")
	}
	for _, operation := range statusMutationRequests {
		for _, status := range []int{302, 307, 308} {
			service, fixture := newStatusMutationFixture("https://example.invalid/custom", operation.method, operation.path, operation.payload, `{}`, nil, status)
			fixture.header.Set("Location", "https://example.invalid/replay")
			client := service.Client.Client
			redirectCalls := 0
			client.CheckRedirect = func(*http.Request, []*http.Request) error { redirectCalls++; return nil }
			policy := reflect.ValueOf(client.CheckRedirect).Pointer()
			if nilResult, err := invokeStatusMutation(service, operation.name); !nilResult || !errors.Is(err, route4me.InvalidStatusCode) || fixture.calls != 1 || !fixture.body.closed || redirectCalls != 0 || service.Client.Client != client || client.Timeout != 7*time.Second || reflect.ValueOf(client.CheckRedirect).Pointer() != policy {
				t.Fatalf("%s redirect replayed request or changed client: %v", operation.name, err)
			}
		}
	}
}

func ExampleRouteStatusService_Update() {
	const payload = `{"status":"Started","lat":0,"lng":0,"event_timestamp":0}`
	service, _ := newStatusMutationFixture("", http.MethodPost, "/api/v5.0/route-status/example-route", payload, `{"route_id":"example-route","status":"Started","started_at":0}`, nil, 200)
	result, err := service.Update("example-route", json.RawMessage(payload), nil)
	if err != nil {
		panic(err)
	}
	fmt.Println(result.RouteID, result.Status, *result.StartedAt)
	// Output: example-route Started 0
}

func ExampleRouteStatusService_Rollback() {
	service, _ := newStatusMutationFixture("", http.MethodGet, "/api/v5.0/route-status/example-route/rollback", "", `{"route_id":"example-route","status":"Planned"}`, nil, 200)
	result, err := service.Rollback("example-route")
	if err != nil {
		panic(err)
	}
	fmt.Println(result.RouteID, result.Status)
	// Output: example-route Planned
}

func ExampleRouteStatusService_SetPlanned() {
	service, _ := newStatusMutationFixture("", http.MethodPost, "/api/v5.0/route-status/planned", `{"route_ids":["route-two","route-one"]}`, `{"data":[{"route_id":"route-two","status":"Planned"},{"route_id":"route-one","status":"Planned"}]}`, nil, 200)
	result, err := service.SetPlanned([]string{"route-two", "route-one"})
	if err != nil {
		panic(err)
	}
	fmt.Println(len(result), result[0].RouteID, result[1].RouteID)
	// Output: 2 route-two route-one
}
