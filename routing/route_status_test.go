package routing_test

import (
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

type routeStatusBody struct {
	io.Reader
	closed bool
}

func (body *routeStatusBody) Close() error {
	body.closed = true
	return nil
}

// routeStatusFixture never delegates to the network, including for default-host
// tests. It accepts one bodyless GET with the specified query fields.
func routeStatusFixture(baseURL, path string, status int, response string, filters ...url.Values) (*routing.RouteStatusService, *int, *routeStatusBody) {
	var service *routing.RouteStatusService
	if baseURL == "" {
		service = routing.NewRouteStatusService("example-key")
		baseURL = "https://wh.route4me.com/modules"
	} else {
		service = routing.NewRouteStatusServiceWithOptions("example-key", 3*time.Second, baseURL)
	}
	expected, err := url.Parse(baseURL)
	if err != nil {
		panic(err)
	}
	calls := 0
	wantQuery := url.Values{"api_key": {"example-key"}, "format": {"json"}}
	for _, values := range filters {
		for name, entries := range values {
			wantQuery[name] = entries
		}
	}
	body := &routeStatusBody{Reader: strings.NewReader(response)}
	service.Client.Client.Transport = calendarTransport(func(request *http.Request) (*http.Response, error) {
		calls++
		if calls != 1 || request.Method != http.MethodGet || request.URL.Scheme != expected.Scheme ||
			request.URL.Host != expected.Host || request.URL.EscapedPath() != expected.EscapedPath()+"/api/v5.0/route-status/"+path ||
			!reflect.DeepEqual(request.URL.Query(), wantQuery) ||
			request.ContentLength != 0 || request.Header.Get("Content-Type") != "" {
			return nil, errors.New("unexpected route-status request")
		}
		if request.Body != nil {
			defer request.Body.Close()
			sent, err := io.ReadAll(request.Body)
			if err != nil || len(sent) != 0 {
				return nil, errors.New("unexpected route-status request body")
			}
		}
		return &http.Response{StatusCode: status, Body: body}, nil
	})
	return service, &calls, body
}

func TestRouteStatusRequests(t *testing.T) {
	for _, baseURL := range []string{"", "https://example.invalid/custom/modules"} {
		for _, history := range []bool{false, true} {
			path, response := "route%2Fone%3F%23%25%20two", `{"route_id":"route-one","status":"planned"}`
			if history {
				path += "/history"
				response = `{"data":[]}`
			}
			service, calls, body := routeStatusFixture(baseURL, path, 200, response)
			client := service.Client.Client
			if history {
				result, err := service.GetHistory("route/one?#% two")
				if err != nil || result == nil || len(result) != 0 {
					t.Fatalf("history request = (%v, %v)", result, err)
				}
			} else {
				result, err := service.Get("route/one?#% two")
				if err != nil || result == nil || result.RouteID != "route-one" || result.Status != "planned" {
					t.Fatalf("status request = (%v, %v)", result, err)
				}
			}
			wantTimeout := 3 * time.Second
			if baseURL == "" {
				wantTimeout = route4me.DefaultTimeout
			}
			if *calls != 1 || !body.closed || service.Client.Client != client || client.Timeout != wantTimeout {
				t.Fatal("request count, response closure or configured client changed")
			}
		}
	}
}

func TestRouteStatusHistoryFilters(t *testing.T) {
	zero, end := int64(0), int64(9007199254740993)
	order, empty := "timestamp +/desc", ""
	for _, tc := range []struct {
		options *routing.RouteStatusHistoryOptions
		query   url.Values
	}{
		{nil, nil}, {&routing.RouteStatusHistoryOptions{}, nil},
		{&routing.RouteStatusHistoryOptions{OrderBy: &empty}, url.Values{"order_by": {""}}},
		{&routing.RouteStatusHistoryOptions{OrderBy: &order, Start: &zero, End: &end},
			url.Values{"order_by": {order}, "start": {"0"}, "end": {"9007199254740993"}}},
	} {
		service, calls, body := routeStatusFixture("", "route%2Fone/history", 200, `{"data":[{"status":"completed"},{"status":"planned"}]}`, tc.query)
		events, err := service.GetHistoryWithOptions("route/one", tc.options)
		if err != nil || len(events) != 2 || events[0].Status != "completed" || events[1].Status != "planned" || *calls != 1 || !body.closed {
			t.Fatalf("filtered history = %+v, %v", events, err)
		}
	}
}

func TestRouteStatusResponse(t *testing.T) {
	service, _, body := routeStatusFixture("https://example.invalid/modules", "route-one", 200,
		`{"route_id":"route-one","optimization_problem_id":"optimization-one","status":"future-status","lat":0,"lng":-74.1234567890123456789,"planned_at":9007199254740993,"started_at":0,"paused_at":null}`)
	result, err := service.Get("route-one")
	if err != nil || result == nil || !body.closed {
		t.Fatalf("status response = (%v, %v)", result, err)
	}
	if result.RouteID != "route-one" || result.OptimizationProblemID != "optimization-one" || result.Status != "future-status" ||
		result.Latitude == nil || result.Latitude.String() != "0" || result.Longitude == nil || result.Longitude.String() != "-74.1234567890123456789" ||
		result.PlannedAt == nil || *result.PlannedAt != 9007199254740993 || result.StartedAt == nil || *result.StartedAt != 0 ||
		result.PausedAt != nil || result.CompletedAt != nil {
		t.Fatal("status response lost numeric precision, explicit zero or nullable fields")
	}
	service, _, _ = routeStatusFixture("https://example.invalid/modules", "route-one", 200, `{}`)
	result, err = service.Get("route-one")
	if err != nil || result == nil || result.Latitude != nil || result.Longitude != nil || result.PlannedAt != nil || result.StartedAt != nil || result.PausedAt != nil || result.CompletedAt != nil {
		t.Fatalf("empty status object = (%v, %v)", result, err)
	}
}

func TestRouteStatusHistoryResponse(t *testing.T) {
	response := `{"data":[{"route_status_history_id":"event-2","route_id":"route-one","member_id":9007199254740993,"status":"started","lat":40.1234567890123456789,"lng":0,"timestamp":9007199254740995,"rollback_timestamp":null},{"route_status_history_id":"event-1","route_id":"route-one","member_id":0,"status":"planned","lat":null,"timestamp":0,"rollback_timestamp":0},{"route_status_history_id":"event-2","status":"future-status"}]}`
	service, calls, body := routeStatusFixture("https://example.invalid/modules", "route-one/history", 200, response)
	result, err := service.GetHistory("route-one")
	if err != nil || len(result) != 3 || *calls != 1 || !body.closed {
		t.Fatalf("history response = (%v, %v)", result, err)
	}
	first, second, third := result[0], result[1], result[2]
	if first.ID != "event-2" || second.ID != "event-1" || third.ID != "event-2" || first.RouteID != "route-one" ||
		first.Status != "started" || second.Status != "planned" || third.Status != "future-status" ||
		first.MemberID == nil || *first.MemberID != 9007199254740993 || first.Timestamp == nil || *first.Timestamp != 9007199254740995 ||
		first.Latitude == nil || first.Latitude.String() != "40.1234567890123456789" || first.Longitude == nil || first.Longitude.String() != "0" || first.RollbackTimestamp != nil {
		t.Fatal("history order, IDs, status or precision changed")
	}
	if second.MemberID == nil || *second.MemberID != 0 || second.Latitude != nil || second.Longitude != nil || second.Timestamp == nil || *second.Timestamp != 0 ||
		second.RollbackTimestamp == nil || *second.RollbackTimestamp != 0 || third.MemberID != nil || third.Timestamp != nil {
		t.Fatal("history missing/null and explicit zero values changed")
	}
	for _, tc := range []struct {
		response string
		nilData  bool
	}{
		{`{"data":[]}`, false},
		{`{"data":null}`, true},
		{`{}`, true},
	} {
		service, calls, body := routeStatusFixture("https://example.invalid/modules", "route-one/history", 200, tc.response)
		result, err := service.GetHistory("route-one")
		if err != nil || len(result) != 0 || (result == nil) != tc.nilData || *calls != 1 || !body.closed {
			t.Fatalf("empty history = (%v, %v)", result, err)
		}
	}
}

type routeStatusBrokenBody struct{}

func (routeStatusBrokenBody) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestRouteStatusErrors(t *testing.T) {
	for _, tc := range []struct {
		path    string
		invalid []string
		call    func(*routing.RouteStatusService) (bool, error)
	}{
		{"route-one", []string{`{"planned_at":"bad"}`, `{"lat":{}}`, `{"status":17}`, `{"completed_at":9223372036854775808}`}, func(service *routing.RouteStatusService) (bool, error) {
			result, err := service.Get("route-one")
			return result == nil, err
		}},
		{"route-one/history", []string{`{"data":{}}`, `{"data":[17]}`, `{"data":[{}, {"member_id":"bad"}]}`, `{"data":[{"timestamp":{}}]}`}, func(service *routing.RouteStatusService) (bool, error) {
			result, err := service.GetHistory("route-one")
			return result == nil, err
		}},
	} {
		t.Run(tc.path, func(t *testing.T) {
			for _, status := range []int{201, 202, 204, 302, 404, 500} {
				response := `{"errors":["synthetic rejection"]}`
				service, calls, body := routeStatusFixture("https://example.invalid/modules", tc.path, status, response)
				nilResult, err := tc.call(service)
				var httpError *routing.RouteStatusHTTPError
				if !nilResult || !errors.As(err, &httpError) || !errors.Is(err, route4me.InvalidStatusCode) || httpError.StatusCode != status ||
					string(httpError.Body) != response || *calls != 1 || !body.closed {
					t.Fatalf("HTTP %d = (%v, %v)", status, nilResult, err)
				}
				if strings.Contains(err.Error(), "synthetic rejection") {
					t.Fatal("HTTP error diagnostic contains response data")
				}
			}
			invalid := append([]string{"", "{", `{} {}`, `[]`, `17`, `"text"`, `null`}, tc.invalid...)
			for _, response := range invalid {
				service, calls, body := routeStatusFixture("https://example.invalid/modules", tc.path, 200, response)
				if nilResult, err := tc.call(service); !nilResult || err == nil || *calls != 1 || !body.closed {
					t.Fatalf("invalid response = (%v, %v)", nilResult, err)
				}
			}
			for _, status := range []int{200, 404} {
				service, calls, body := routeStatusFixture("https://example.invalid/modules", tc.path, status, "")
				body.Reader = io.MultiReader(strings.NewReader(`{}`), routeStatusBrokenBody{})
				if nilResult, err := tc.call(service); !nilResult || !errors.Is(err, io.ErrUnexpectedEOF) || *calls != 1 || !body.closed {
					t.Fatalf("read failure = (%v, %v)", nilResult, err)
				}
			}
			service, calls, body := routeStatusFixture("https://example.invalid/modules", tc.path, 200, `{}`)
			strict := service.Client.Client.Transport
			failure := errors.New("synthetic status transport failure")
			service.Client.Client.Transport = calendarTransport(func(request *http.Request) (*http.Response, error) {
				response, err := strict.RoundTrip(request)
				if err != nil {
					return nil, err
				}
				response.Body.Close()
				return nil, failure
			})
			if nilResult, err := tc.call(service); !nilResult || !errors.Is(err, failure) || *calls != 1 || !body.closed {
				t.Fatalf("transport failure = (%v, %v)", nilResult, err)
			}
		})
	}
}

func TestRouteStatusInvalidID(t *testing.T) {
	service := routing.NewRouteStatusService("example-key")
	calls := 0
	service.Client.Client.Transport = calendarTransport(func(*http.Request) (*http.Response, error) {
		calls++
		return nil, errors.New("unexpected request")
	})
	for _, id := range []string{"", ".", ".."} {
		if result, err := service.Get(id); result != nil || err == nil {
			t.Fatal("invalid status route ID accepted")
		}
		if result, err := service.GetHistory(id); result != nil || err == nil {
			t.Fatal("invalid history route ID accepted")
		}
	}
	if calls != 0 {
		t.Fatalf("invalid IDs made %d requests", calls)
	}
}

func ExampleRouteStatusService_Get() {
	// The transport returns synthetic data. In an application, initialize
	// routing.NewRouteStatusService with your API key and supply a route ID.
	service, _, _ := routeStatusFixture("https://example.invalid/modules", "route-one", 200,
		`{"route_id":"route-one","status":"planned","planned_at":1700000000}`)
	status, err := service.Get("route-one")
	if err != nil {
		fmt.Println("Read status failed:", err)
		return
	}
	fmt.Println(status.RouteID, status.Status)
	if status.PlannedAt != nil {
		fmt.Println("Planned at:", *status.PlannedAt)
	}
	// Output:
	// route-one planned
	// Planned at: 1700000000
}

func ExampleRouteStatusService_GetHistoryWithOptions() {
	start := int64(1700000000)
	service, _, _ := routeStatusFixture("https://example.invalid", "demo/history", 200,
		`{"data":[{"status":"started"}]}`, url.Values{"start": {"1700000000"}})
	events, err := service.GetHistoryWithOptions("demo", &routing.RouteStatusHistoryOptions{Start: &start})
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, event := range events {
		fmt.Println(event.Status)
	}
	// Output: started
}

func ExampleRouteStatusService_GetHistory() {
	service, _, _ := routeStatusFixture("https://example.invalid/modules", "route-one/history", 200,
		`{"data":[{"route_status_history_id":"event-1","status":"planned","timestamp":1700000000},{"route_status_history_id":"event-2","status":"started","timestamp":1700000300}]}`)
	events, err := service.GetHistory("route-one")
	if err != nil {
		fmt.Println("Read history failed:", err)
		return
	}
	// Keep the response order; this read does not change or roll back status.
	for _, event := range events {
		fmt.Println(event.ID, event.Status)
	}
	// Output:
	// event-1 planned
	// event-2 started
}
