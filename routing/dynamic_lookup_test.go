package routing_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/routing"
)

// This transport permits one exact synthetic request and never uses a network.
func dynamicLookupFixture(baseURL, expectedBody string, status int, response string) (*routing.V5Service, *int, *routeStatusBody) {
	const apiKey = "synthetic +&? key"
	var service *routing.V5Service
	if baseURL == "" {
		service = routing.NewV5Service(apiKey)
		baseURL = routing.V5BaseURL
	} else {
		service = routing.NewV5ServiceWithOptions(apiKey, 9*time.Second, baseURL)
	}
	expected, err := url.Parse(baseURL)
	if err != nil {
		panic(err)
	}
	calls := 0
	body := &routeStatusBody{Reader: strings.NewReader(response)}
	service.Client.Client.Transport = calendarTransport(func(request *http.Request) (*http.Response, error) {
		calls++
		if calls != 1 || request.Method != http.MethodPost || request.URL.Scheme != expected.Scheme ||
			request.URL.Host != expected.Host || request.URL.EscapedPath() != expected.EscapedPath()+"/api/v5.0/routes/lookup-for-new-destination" ||
			!reflect.DeepEqual(request.URL.Query(), url.Values{"api_key": {apiKey}, "format": {"json"}}) ||
			request.Header.Get("Content-Type") != "application/json" || request.Body == nil {
			return nil, errors.New("unexpected dynamic lookup request")
		}
		defer request.Body.Close()
		sent, err := io.ReadAll(request.Body)
		if err != nil || strings.TrimSpace(string(sent)) != expectedBody {
			return nil, errors.New("unexpected dynamic lookup body")
		}
		return &http.Response{StatusCode: status, Body: body}, nil
	})
	return service, &calls, body
}

func TestDynamicRouteLookupRequests(t *testing.T) {
	zeroLimit := int64(0)
	zeroIncrease := float64(0)
	for _, baseURL := range []string{"", "https://example.invalid/custom/modules"} {
		for _, tc := range []struct {
			name    string
			request routing.DynamicInsertRequest
			body    string
		}{
			{"defaults", routing.DynamicInsertRequest{}, `{"lat":0,"lng":0}`},
			{"empty-ids", routing.DynamicInsertRequest{RouteIDs: []string{}}, `{"lat":0,"lng":0}`},
			{"date", routing.DynamicInsertRequest{Latitude: 1.25, Longitude: -2.5, ScheduledFor: "2030-01-02"}, `{"lat":1.25,"lng":-2.5,"scheduled_for":"2030-01-02"}`},
			{"ids-and-zero-options", routing.DynamicInsertRequest{RouteIDs: []string{"route-b", "route-a", "route-b"}, LookupResultsLimit: &zeroLimit, RecommendBy: "distance", MaxIncreasePercentAllowed: &zeroIncrease}, `{"lat":0,"lng":0,"route_ids":["route-b","route-a","route-b"],"lookup_results_limit":0,"recommend_by":"distance","max_increase_percent_allowed":0}`},
		} {
			t.Run(tc.name+baseURL, func(t *testing.T) {
				before, err := json.Marshal(tc.request)
				if err != nil {
					t.Fatal(err)
				}
				service, calls, body := dynamicLookupFixture(baseURL, tc.body, 200, `[]`)
				client, transport := service.Client.Client, service.Client.Client.Transport
				result, err := service.LookupRoutesForNewDestination(&tc.request)
				if err != nil || result == nil || len(result) != 0 || *calls != 1 || !body.closed {
					t.Fatalf("lookup failed: %v", err)
				}
				after, err := json.Marshal(tc.request)
				if err != nil || string(before) != string(after) {
					t.Fatal("request changed")
				}
				wantTimeout := 9 * time.Second
				if baseURL == "" {
					wantTimeout = route4me.DefaultTimeout
				}
				if service.Client.Client != client || reflect.ValueOf(client.Transport).Pointer() != reflect.ValueOf(transport).Pointer() || client.Timeout != wantTimeout {
					t.Fatal("configured client changed")
				}
			})
		}
	}
	limit, increase := int64(4), 12.5
	for _, mode := range []string{"optimal_anywhere", "optimal_after_last_visited", "end_of_route", "beginning_of_route"} {
		request := &routing.DynamicInsertRequest{ScheduledFor: "2030-01-02", InsertMode: mode, LookupResultsLimit: &limit, RecommendBy: "duration", MaxIncreasePercentAllowed: &increase}
		want := `{"lat":0,"lng":0,"scheduled_for":"2030-01-02","insert_mode":"` + mode + `","lookup_results_limit":4,"recommend_by":"duration","max_increase_percent_allowed":12.5}`
		service, calls, body := dynamicLookupFixture("https://example.invalid", want, 200, `[]`)
		if _, err := service.LookupRoutesForNewDestination(request); err != nil || *calls != 1 || !body.closed {
			t.Fatalf("mode failed: %v", err)
		}
	}
}

func TestDynamicRouteLookupResponse(t *testing.T) {
	response := `[{"route_name":"synthetic candidate","route_id":"route-b","recommended_insertion_stop_number":9007199254740993,"old_distance":0,"new_distance":0.1234567890123456789,"old_time":1e3,"new_time":1001.5,"percentage_distance_increase":-1.25,"percentage_time_increase":0,"time_violation":null},{"route_id":"route-a","time_violation":0}]`
	service, calls, body := dynamicLookupFixture("https://example.invalid", `{"lat":0,"lng":0}`, 200, response)
	result, err := service.LookupRoutesForNewDestination(&routing.DynamicInsertRequest{})
	if err != nil || len(result) != 2 || *calls != 1 || !body.closed {
		t.Fatalf("lookup response failed: %v", err)
	}
	first := result[0]
	if first.RouteName != "synthetic candidate" || first.RouteID != "route-b" || result[1].RouteID != "route-a" {
		t.Fatal("candidate order or identity changed")
	}
	for _, field := range []struct {
		value *json.Number
		want  string
	}{
		{first.RecommendedInsertionStopNumber, "9007199254740993"}, {first.OldDistance, "0"}, {first.NewDistance, "0.1234567890123456789"},
		{first.OldTime, "1e3"}, {first.NewTime, "1001.5"}, {first.PercentageDistanceIncrease, "-1.25"}, {first.PercentageTimeIncrease, "0"}, {result[1].TimeViolation, "0"},
	} {
		if field.value == nil || field.value.String() != field.want {
			t.Fatal("numeric precision or presence changed")
		}
	}
	if first.TimeViolation != nil || result[1].OldDistance != nil {
		t.Fatal("null or missing value changed")
	}
	for _, empty := range []string{`[]`, `null`} {
		service, calls, body = dynamicLookupFixture("https://example.invalid", `{"lat":0,"lng":0}`, 200, empty)
		result, err = service.LookupRoutesForNewDestination(&routing.DynamicInsertRequest{})
		if err != nil || len(result) != 0 || (result == nil) != (empty == "null") || *calls != 1 || !body.closed {
			t.Fatalf("empty response failed: %v", err)
		}
	}
}

func TestDynamicRouteLookupErrors(t *testing.T) {
	for _, response := range []string{`{}`, `{"data":[]}`, `false`, `"invalid"`, `[{`, `[{"old_distance":{}}]`, `[{"route_id":1}]`, `[] trailing`} {
		service, calls, body := dynamicLookupFixture("https://example.invalid", `{"lat":0,"lng":0}`, 200, response)
		result, err := service.LookupRoutesForNewDestination(&routing.DynamicInsertRequest{})
		if err == nil || result != nil || *calls != 1 || !body.closed {
			t.Fatal("invalid response accepted")
		}
	}
	for _, status := range []int{201, 202, 406, 500} {
		service, calls, body := dynamicLookupFixture("https://example.invalid", `{"lat":0,"lng":0}`, status, `{"errors":["synthetic rejection"]}`)
		result, err := service.LookupRoutesForNewDestination(&routing.DynamicInsertRequest{})
		if err == nil || result != nil || *calls != 1 || !body.closed {
			t.Fatal("unexpected status accepted")
		}
	}
	for _, request := range []*routing.DynamicInsertRequest{nil, {Latitude: math.NaN()}, {Longitude: math.Inf(1)}} {
		service, calls, _ := dynamicLookupFixture("https://example.invalid", "", 200, `[]`)
		result, err := service.LookupRoutesForNewDestination(request)
		if err == nil || result != nil || *calls != 0 {
			t.Fatal("invalid request reached transport")
		}
	}
	service, calls, body := dynamicLookupFixture("https://example.invalid", `{"lat":0,"lng":0}`, 200, `[]`)
	body.Reader = io.MultiReader(strings.NewReader(`[{"route_id":"partial"}`), dataTableReadError{})
	if result, err := service.LookupRoutesForNewDestination(&routing.DynamicInsertRequest{}); !errors.Is(err, io.ErrUnexpectedEOF) || result != nil || *calls != 1 || !body.closed {
		t.Fatal("partial read error lost")
	}
	want := errors.New("synthetic transport failure")
	service.Client.Client.Transport = calendarTransport(func(*http.Request) (*http.Response, error) { return nil, want })
	if result, err := service.LookupRoutesForNewDestination(&routing.DynamicInsertRequest{}); !errors.Is(err, want) || result != nil {
		t.Fatal("transport error lost")
	}
}

func ExampleV5Service_LookupRoutesForNewDestination() {
	service, _, _ := dynamicLookupFixture("", `{"lat":0,"lng":0,"scheduled_for":"2030-01-02","insert_mode":"beginning_of_route"}`, 200, `[{"route_id":"synthetic-route","recommended_insertion_stop_number":1}]`)
	candidates, err := service.LookupRoutesForNewDestination(&routing.DynamicInsertRequest{
		ScheduledFor: "2030-01-02",
		InsertMode:   "beginning_of_route",
	})
	if err != nil {
		fmt.Println("lookup failed:", err)
		return
	}
	// This reports a prediction. No destination has been inserted.
	for _, candidate := range candidates {
		fmt.Println(candidate.RouteID, candidate.RecommendedInsertionStopNumber)
	}
	// Output: synthetic-route 1
}
