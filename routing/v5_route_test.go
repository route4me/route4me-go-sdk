package routing_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/routing"
)

type v5RouteFixture struct {
	base, method, path, payload string
	query                       url.Values
	status, calls               int
	body                        *routeStatusBody
	err                         error
	request                     *http.Request
}

func (f *v5RouteFixture) RoundTrip(req *http.Request) (*http.Response, error) {
	f.calls++
	f.request = req
	if f.calls != 1 || req.Method != f.method || req.URL.Scheme+"://"+req.URL.Host+req.URL.EscapedPath() != f.base+f.path || req.URL.Fragment != "" || req.URL.RawQuery != f.query.Encode() || req.Header.Get("Accept") != "application/json" || req.Header.Get("Authorization") != "" {
		return nil, errors.New("unexpected synthetic v5 route request")
	}
	if f.method == http.MethodGet {
		if req.Body != nil || req.ContentLength != 0 || req.GetBody != nil || req.Header.Get("Content-Type") != "" {
			return nil, errors.New("unexpected synthetic GET body")
		}
	} else {
		if req.Body == nil || req.Header.Get("Content-Type") != "application/json" {
			return nil, errors.New("missing synthetic PUT body")
		}
		body, err := io.ReadAll(req.Body)
		req.Body.Close()
		if err != nil || string(body) != f.payload || req.ContentLength != int64(len(body)) {
			return nil, errors.New("synthetic route body changed")
		}
	}
	if f.err != nil {
		return nil, f.err
	}
	return &http.Response{StatusCode: f.status, Body: f.body, Header: http.Header{"Location": {"https://must-not-follow.invalid"}}, Request: req}, nil
}

func newV5RouteFixture(base, method, path, payload, response string, query url.Values) (*routing.V5Service, *v5RouteFixture) {
	const key = "synthetic +&?key"
	var service *routing.V5Service
	if base == "" {
		service = routing.NewV5Service(key)
		base = routing.V5BaseURL
	} else {
		service = routing.NewV5ServiceWithOptions(key, 9*time.Second, base)
	}
	values := url.Values{"api_key": {key}}
	for k, v := range query {
		values[k] = append([]string(nil), v...)
	}
	f := &v5RouteFixture{base: base, method: method, path: path, payload: payload, query: values, status: 200, body: &routeStatusBody{Reader: strings.NewReader(response)}}
	service.Client.Client.Transport = f
	return service, f
}

func TestV5RouteDetailRequests(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodPut} {
		for _, base := range []string{"", "https://routes.invalid/prefix"} {
			t.Run(method+base, func(t *testing.T) {
				id := "route/?#%雪"
				path := "/api/v5.0/routes"
				var query url.Values
				payload := json.RawMessage(" {\"parameters\":{\"route_name\":\"\",\"route_time\":0},\"addresses\":[{\"route_destination_id\":9007199254740993},{\"lat\":0,\"lng\":0}],\"approved_for_execution\":false,\"unlink_from_master_optimization\":false} \n")
				before := string(payload)
				if method == http.MethodGet {
					path += "/route%2F%3F%23%25%E9%9B%AA"
				} else {
					query = url.Values{"route_id": {id}}
				}
				s, f := newV5RouteFixture(base, method, path, before, `{"data":{"route_id":"synthetic"}}`, query)
				client := s.Client.Client
				jar, _ := cookiejar.New(nil)
				client.Jar = jar
				redirects := 0
				client.CheckRedirect = func(*http.Request, []*http.Request) error { redirects++; return nil }
				policy := reflect.ValueOf(client.CheckRedirect).Pointer()
				var err error
				if method == http.MethodGet {
					_, err = s.GetRoute(id)
				} else {
					_, err = s.UpdateRoute(&routing.V5RouteUpdateQuery{RouteID: id}, payload)
				}
				if err != nil || f.calls != 1 || !f.body.closed || string(payload) != before {
					t.Fatalf("route request changed: %v", err)
				}
				timeout := 9 * time.Second
				if base == "" {
					timeout = route4me.DefaultTimeout
				}
				if s.Client.Client != client || client.Transport != f || client.Timeout != timeout || client.Jar != jar || reflect.ValueOf(client.CheckRedirect).Pointer() != policy || redirects != 0 {
					t.Fatal("caller client changed")
				}
				if method == http.MethodPut {
					payload[1] = '['
					retained, err := f.request.GetBody()
					if err != nil {
						t.Fatal(err)
					}
					stored, err := io.ReadAll(retained)
					retained.Close()
					if err != nil || string(stored) != before {
						t.Fatal("request body aliases caller memory")
					}
				}
			})
		}
	}
}

func TestV5RouteDetailQuery(t *testing.T) {
	falsy, truthy := false, true
	zero := int64(0)
	wide := int64(9223372036854775807)
	unsigned := uint64(0)
	empty := ""
	text := " +&?雪"
	query := &routing.V5RouteUpdateQuery{RouteID: "synthetic", Directions: &falsy, RoutePathOutput: &empty, DeviceTrackingHistory: &falsy, Limit: &unsigned, Offset: &unsigned, StartDate: &empty, EndDate: &empty, UseTimezone: &falsy, Timezone: &text, UseCombinedTimestamp: &falsy, Original: &falsy, Notes: &truthy, OrderInventory: &falsy, Remaining: &falsy, Query: &text, Reoptimize: &falsy, DisableOptimization: &truthy, Optimize: &empty, RecomputeDirections: &falsy, ResponseFormat: &empty, RouteDestinationID: &wide, Redirect: &truthy, BundlingItems: &falsy, CompressPathPoints: &falsy, Page: &zero, PerPage: &zero}
	before := *query
	expected := url.Values{"route_id": {"synthetic"}, "directions": {"0"}, "route_path_output": {""}, "device_tracking_history": {"0"}, "limit": {"0"}, "offset": {"0"}, "start_date": {""}, "end_date": {""}, "use_timezone": {"0"}, "timezone": {text}, "use_combined_timestamp": {"0"}, "original": {"0"}, "notes": {"1"}, "order_inventory": {"0"}, "remaining": {"0"}, "query": {text}, "reoptimize": {"0"}, "disable_optimization": {"1"}, "optimize": {""}, "recompute_directions": {"0"}, "response_format": {""}, "route_destination_id": {"9223372036854775807"}, "redirect": {"1"}, "bundling_items": {"0"}, "compress_path_points": {"0"}, "page": {"0"}, "per_page": {"0"}}
	s, f := newV5RouteFixture("", http.MethodPut, "/api/v5.0/routes", `{}`, `{}`, expected)
	if _, err := s.UpdateRoute(query, json.RawMessage(`{}`)); err != nil || f.calls != 1 || !reflect.DeepEqual(*query, before) {
		t.Fatalf("query precision/presence changed: %v", err)
	}
	for _, emptyQuery := range []*routing.V5RouteUpdateQuery{nil, {}} {
		body := json.RawMessage(`{"filters":{"route_id":"synthetic-filter"},"parameters":{"route_name":""}}`)
		s, f := newV5RouteFixture("", http.MethodPut, "/api/v5.0/routes", string(body), `{}`, nil)
		if _, err := s.UpdateRoute(emptyQuery, body); err != nil || f.calls != 1 {
			t.Fatalf("body filters were moved into query or ID was required: %v", err)
		}
	}
}

func TestV5RouteDetailResponses(t *testing.T) {
	for _, body := range []string{` {"data":{"route_id":"synthetic","member_id":9007199254740993,"route_cost":0.000000000000000000123,"addresses":[{"route_destination_id":"184467440737095516160","is_visited":"1"}],"unknown":false},"extra":{"n":184467440737095516160}} `, `{"data":{}}`, `{"data":null}`, `{}`} {
		s, f := newV5RouteFixture("", http.MethodGet, "/api/v5.0/routes/synthetic", "", body, nil)
		got, err := s.GetRoute("synthetic")
		if err != nil || string(got.Raw) != body || !f.body.closed {
			t.Fatalf("GET envelope changed: %v", err)
		}
		var want struct{ Data json.RawMessage }
		json.Unmarshal([]byte(body), &want)
		if string(got.Data) != string(want.Data) {
			t.Fatal("data presence/precision changed")
		}
		original := string(got.Data)
		got.Raw[0] = ' '
		if string(got.Data) != original {
			t.Fatal("data aliases envelope")
		}
	}
	for _, body := range []string{`{"route_id":"synthetic","member_id":9007199254740993,"parameters":{"route_time":0,"route_name":""},"addresses":[{"route_destination_id":"184467440737095516160"}],"extra":false}`, `{}`} {
		s, f := newV5RouteFixture("", http.MethodPut, "/api/v5.0/routes", `{}`, body, url.Values{"route_id": {"synthetic"}})
		got, err := s.UpdateRoute(&routing.V5RouteUpdateQuery{RouteID: "synthetic"}, json.RawMessage(`{}`))
		if err != nil || string(got) != body || !f.body.closed {
			t.Fatalf("PUT bare response changed: %v", err)
		}
	}
	for _, method := range []string{http.MethodGet, http.MethodPut} {
		for _, status := range []int{200, 202} {
			path := "/api/v5.0/routes"
			var query url.Values
			if method == http.MethodGet {
				path += "/synthetic"
			} else {
				query = url.Values{"route_id": {"synthetic"}}
			}
			s, f := newV5RouteFixture("", method, path, `{}`, `{}`, query)
			f.status = status
			var err error
			if method == http.MethodGet {
				_, err = s.GetRoute("synthetic")
			} else {
				_, err = s.UpdateRoute(&routing.V5RouteUpdateQuery{RouteID: "synthetic"}, json.RawMessage(`{}`))
			}
			if err != nil {
				t.Fatalf("SDK successful status rejected: %v", err)
			}
		}
	}
}

func TestV5RouteDetailErrors(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodPut} {
		for _, failure := range []string{"transport", "read", "http-read", "301", "302", "303", "307", "308", "404", "500", "null", "array", "json", "trailing"} {
			t.Run(method+failure, func(t *testing.T) {
				path := "/api/v5.0/routes"
				var query url.Values
				if method == http.MethodGet {
					path += "/synthetic"
				} else {
					query = url.Values{"route_id": {"synthetic"}}
				}
				s, f := newV5RouteFixture("", method, path, `{}`, `{}`, query)
				switch failure {
				case "transport":
					f.err = context.DeadlineExceeded
				case "read", "http-read":
					f.body.Reader = io.MultiReader(strings.NewReader("partial"), geometryReadFailure{})
					if failure == "http-read" {
						f.status = 500
					}
				case "null":
					f.body.Reader = strings.NewReader("null")
				case "array":
					f.body.Reader = strings.NewReader("[]")
				case "json":
					f.body.Reader = strings.NewReader("{")
				case "trailing":
					f.body.Reader = strings.NewReader("{} trailing")
				default:
					fmt.Sscan(failure, &f.status)
				}
				var err error
				if method == http.MethodGet {
					_, err = s.GetRoute("synthetic")
				} else {
					_, err = s.UpdateRoute(&routing.V5RouteUpdateQuery{RouteID: "synthetic"}, json.RawMessage(`{}`))
				}
				if err == nil || f.calls != 1 || (failure != "transport" && !f.body.closed) || strings.Contains(err.Error(), "api_key") {
					t.Fatal("error/closure/one-request contract changed")
				}
				switch failure {
				case "transport":
					var timeout interface{ Timeout() bool }
					if !errors.Is(err, context.DeadlineExceeded) || !errors.As(err, &timeout) || !timeout.Timeout() {
						t.Fatal("transport cause lost")
					}
				case "read", "http-read":
					if !errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, route4me.InvalidStatusCode) {
						t.Fatal("read error precedence lost")
					}
				case "null", "array", "json", "trailing":
				default:
					if !errors.Is(err, route4me.InvalidStatusCode) {
						t.Fatal("HTTP status cause lost")
					}
				}
			})
		}
	}
	for _, body := range []string{`{"data":[]}`, `{"data":"synthetic-private"}`, `{"data":1}`} {
		s, f := newV5RouteFixture("", http.MethodGet, "/api/v5.0/routes/synthetic", "", body, nil)
		if _, err := s.GetRoute("synthetic"); err == nil || strings.Contains(err.Error(), "synthetic-private") || !f.body.closed {
			t.Fatal("invalid data shape accepted or leaked")
		}
	}
}

func TestV5RouteDetailValidation(t *testing.T) {
	s, f := newV5RouteFixture("", http.MethodPut, "/api/v5.0/routes", "", "", nil)
	for _, id := range []string{"", ".", ".."} {
		if _, err := s.GetRoute(id); err == nil {
			t.Fatal("invalid path ID accepted")
		}
	}
	for _, body := range []string{"", "null", "[]", "1", "{", "{} trailing"} {
		if _, err := s.UpdateRoute(&routing.V5RouteUpdateQuery{RouteID: "synthetic"}, json.RawMessage(body)); err == nil {
			t.Fatal("invalid object body accepted")
		}
	}
	if f.calls != 0 {
		t.Fatal("invalid input reached transport")
	}
}

func ExampleV5Service_GetRoute() {
	// The helper configures the WH modules service with a strict in-memory
	// transport; no provider call is made. Decode known fields using Route.
	s, _ := newV5RouteFixture("", http.MethodGet, "/api/v5.0/routes/synthetic", "", `{"data":{"route_id":"synthetic","parameters":{"route_name":"Synthetic route"}}}`, nil)
	result, err := s.GetRoute("synthetic")
	if err != nil {
		fmt.Println(err)
		return
	}
	var route routing.Route
	if err := json.Unmarshal(result.Data, &route); err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(route.ID, route.Parameters.Name)
	// Output: synthetic Synthetic route
}

func ExampleV5Service_UpdateRoute() {
	// Raw JSON retains the explicit empty name and zero time. Omitted address
	// fields remain absent, rather than becoming zero-valued destination data.
	body := json.RawMessage(`{"parameters":{"route_name":"","route_time":0}}`)
	s, _ := newV5RouteFixture("", http.MethodPut, "/api/v5.0/routes", string(body), `{"route_id":"synthetic","parameters":{"route_name":""}}`, url.Values{"route_id": {"synthetic"}, "reoptimize": {"0"}})
	no := false
	result, err := s.UpdateRoute(&routing.V5RouteUpdateQuery{RouteID: "synthetic", Reoptimize: &no}, body)
	if err != nil {
		fmt.Println(err)
		return
	}
	var route routing.Route
	if err := json.Unmarshal(result, &route); err != nil {
		fmt.Println(err)
		return
	}
	fmt.Printf("%s %q\n", route.ID, route.Parameters.Name)
	// Output: synthetic ""
}
