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
	"github.com/route4me/route4me-go-sdk/utils"
)

func newRouteJSONFixture(merge bool, payload, response string) (*routing.Service, *routeGeometryFixture) {
	service, fixture := newRouteGeometryFixture(http.MethodPost, payload, response)
	fixture.query = url.Values{"api_key": {"synthetic +&key"}}
	if merge {
		fixture.path = "/actions/merge_routes.php"
	}
	return service, fixture
}

func callRouteJSON(service *routing.Service, merge bool, ids []string) (*routing.RouteJSONResponse, error) {
	if merge {
		result, err := service.MergeRoutesJSON(ids)
		if result == nil {
			return nil, err
		}
		return &result.RouteJSONResponse, err
	}
	result, err := service.DuplicateRoutes(ids)
	if result == nil {
		return nil, err
	}
	return &result.RouteJSONResponse, err
}

func TestRouteJSONOperationRequests(t *testing.T) {
	for _, merge := range []bool{false, true} {
		for _, tc := range []struct {
			name  string
			ids   []string
			array string
		}{
			{"nil", nil, ""},
			{"empty", []string{}, "[]"},
			{"one", []string{"route-a"}, `["route-a"]`},
			{"ordered", []string{"route-b", "", " route,a ", "route-b", "a+&/?é"}, `["route-b",""," route,a ","route-b","a+\u0026/?é"]`},
		} {
			t.Run(fmt.Sprintf("merge=%t/%s", merge, tc.name), func(t *testing.T) {
				payload := tc.array
				response := `{"success":true,"optimization_problem_id":"problem-new"}`
				if !merge {
					payload = `{"duplicate_routes_id":` + tc.array + `}`
					if tc.ids == nil {
						payload = `{}`
					}
					response = `{"status":true,"route_ids":["new-b","new-a","new-b"]}`
				}
				service, fixture := newRouteJSONFixture(merge, payload, response)
				before := append([]string{}, tc.ids...)
				client, httpClient := service.Client, service.Client.Client
				result, err := callRouteJSON(service, merge, tc.ids)
				if merge && tc.ids == nil {
					if err == nil || result != nil || fixture.calls != 0 {
						t.Fatal("nil merge input must fail before transport")
					}
					return
				}
				if err != nil || result == nil || result.StatusCode != 200 || string(result.Body) != response || fixture.calls != 1 || !fixture.body.closed {
					t.Fatal("JSON route request, raw response or closure changed", err)
				}
				result.Headers.Set("X-Synthetic", "changed")
				if fixture.headers.Get("X-Synthetic") != "original" || !reflect.DeepEqual(append([]string{}, tc.ids...), before) || client != service.Client || httpClient != client.Client || httpClient.Transport != fixture || httpClient.Timeout != 11*time.Second || client.BaseURL != fixture.base {
					t.Fatal("request mutated IDs, headers or the configured client")
				}
			})
		}
	}
}

func TestRouteJSONOperationResponses(t *testing.T) {
	for _, status := range []int{200, 201, 202, 299} {
		for _, success := range []bool{false, true} {
			body := fmt.Sprintf(` {"status":%t,"route_ids":["new-b","new-a","new-b"],"future":{"id":9007199254740993,"value":null}} `, success)
			service, fixture := newRouteJSONFixture(false, `{"duplicate_routes_id":["route-a"]}`, body)
			fixture.status = status
			result, err := service.DuplicateRoutes([]string{"route-a"})
			if err != nil || result.Status != success || !reflect.DeepEqual(result.RouteIDs, []string{"new-b", "new-a", "new-b"}) || string(result.Body) != body || result.StatusCode != status {
				t.Fatal("duplication acknowledgment or raw metadata changed")
			}
			for _, id := range []string{"problem-a", ""} {
				body = fmt.Sprintf(`{"success":%t,"optimization_problem_id":%q,"future":9007199254740993}`, success, id)
				service, fixture = newRouteJSONFixture(true, `["route-a"]`, body)
				fixture.status = status
				merged, err := service.MergeRoutesJSON([]string{"route-a"})
				if (success && err != nil) || (!success && !errors.Is(err, utils.ErrOperationFailed)) || merged == nil || merged.Success != success || merged.OptimizationProblemID != id || string(merged.Body) != body || merged.StatusCode != status || fixture.calls != 1 {
					t.Fatal("merge acknowledgment, identifier or application failure changed")
				}
			}
		}
	}
	for _, body := range []string{`{}`, `{"status":false,"route_ids":null}`, `{"status":true,"route_ids":[]}`} {
		service, _ := newRouteJSONFixture(false, `{}`, body)
		result, err := service.DuplicateRoutes(nil)
		if err != nil || string(result.Body) != body {
			t.Fatal("default-valued duplication acknowledgment changed")
		}
	}
	for _, merge := range []bool{false, true} {
		invalid := []string{"", `null`, `[]`, `true`, `"text"`, `{`, `{} {}`}
		if merge {
			invalid = append(invalid, `{}`, `{"success":true}`, `{"optimization_problem_id":"x"}`, `{"success":null,"optimization_problem_id":"x"}`, `{"success":true,"optimization_problem_id":null}`, `{"success":1,"optimization_problem_id":"x"}`, `{"success":true,"optimization_problem_id":42}`)
		} else {
			invalid = append(invalid, `{"status":1}`, `{"route_ids":[42]}`, `{"route_ids":{}}`)
		}
		for _, body := range invalid {
			payload := `[]`
			if !merge {
				payload = `{"duplicate_routes_id":[]}`
			}
			service, fixture := newRouteJSONFixture(merge, payload, body)
			result, err := callRouteJSON(service, merge, []string{})
			if err == nil || result == nil || string(result.Body) != body || !fixture.body.closed || errors.Is(err, utils.ErrOperationFailed) {
				t.Fatal("malformed response accepted or original body lost")
			}
		}
	}
}

func TestRouteJSONOperationErrors(t *testing.T) {
	for _, merge := range []bool{false, true} {
		for _, failure := range []string{"transport", "read", "http-read", "http", "307", "308", "empty204"} {
			t.Run(fmt.Sprintf("merge=%t/%s", merge, failure), func(t *testing.T) {
				payload := `["route-a"]`
				if !merge {
					payload = `{"duplicate_routes_id":["route-a"]}`
				}
				service, fixture := newRouteJSONFixture(merge, payload, "partial")
				cause := errors.New("synthetic secret detail")
				switch failure {
				case "transport":
					fixture.err = cause
				case "http", "http-read":
					fixture.status = 400
				case "307":
					fixture.status = 307
				case "308":
					fixture.status = 308
				case "empty204":
					fixture.status = 204
					fixture.body.Reader = strings.NewReader("")
				}
				if failure == "read" || failure == "http-read" {
					fixture.body.Reader = io.MultiReader(strings.NewReader("partial"), noteReadFailure{})
				}
				fixture.headers.Set("Location", "https://elsewhere.invalid/route")
				redirects := 0
				policy := errors.New("original redirect policy")
				service.Client.Client.CheckRedirect = func(*http.Request, []*http.Request) error { redirects++; return policy }
				result, err := callRouteJSON(service, merge, []string{"route-a"})
				if err == nil || fixture.calls != 1 || redirects != 0 || (failure != "transport" && !fixture.body.closed) || service.Client.Client.CheckRedirect(nil, nil) != policy || redirects != 1 || strings.Contains(err.Error(), "synthetic") || strings.Contains(err.Error(), "api_key") || strings.Contains(err.Error(), "partial") {
					t.Fatal("failure lost closure, replayed, changed the client or leaked details")
				}
				if failure == "transport" {
					var requestErr *url.Error
					if result != nil || !errors.Is(err, cause) || !errors.As(err, &requestErr) {
						t.Fatal("transport cause lost")
					}
					return
				}
				if result == nil || result.StatusCode != fixture.status || result.Headers.Get("Location") == "" {
					t.Fatal("response metadata lost")
				}
				if failure == "empty204" {
					if len(result.Body) != 0 || errors.Is(err, route4me.InvalidStatusCode) {
						t.Fatal("empty successful HTTP response treated as an acknowledgment")
					}
					return
				}
				if string(result.Body) != "partial" {
					t.Fatal("partial response lost")
				}
				if failure == "read" || failure == "http-read" {
					if !errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, route4me.InvalidStatusCode) {
						t.Fatal("read error precedence changed")
					}
				} else {
					var statusErr *routing.RouteJSONHTTPError
					if !errors.As(err, &statusErr) || statusErr.StatusCode != fixture.status || !errors.Is(err, route4me.InvalidStatusCode) {
						t.Fatal("HTTP error lost")
					}
				}
			})
		}
	}
}

func TestRouteJSONOperationOwnership(t *testing.T) {
	ids := []string{"route-a"}
	service, fixture := newRouteJSONFixture(false, `{"duplicate_routes_id":["route-a"]}`, `{"status":true,"route_ids":["new-a"]}`)
	fixture.base = "https://api.route4me.com"
	service.Client.BaseURL = fixture.base
	service.Client.Client.Transport = calendarTransport(func(request *http.Request) (*http.Response, error) {
		ids[0] = "changed after serialization"
		return fixture.RoundTrip(request)
	})
	result, err := service.DuplicateRoutes(ids)
	if err != nil || fixture.calls != 1 || result.RouteIDs[0] != "new-a" {
		t.Fatal("request bytes alias the caller slice")
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(result.Body, &raw); err != nil || string(raw["route_ids"]) != `["new-a"]` {
		t.Fatal("raw acknowledgment lost")
	}
}

func ExampleService_DuplicateRoutes() {
	service, fixture := newRouteJSONFixture(false, `{"duplicate_routes_id":["route-a","route-b"]}`, `{"status":true,"route_ids":["new-a","new-b"]}`)
	// Use the published host with an in-memory transport and synthetic credentials.
	fixture.base = "https://api.route4me.com"
	service.Client = route4me.NewClientWithOptions("synthetic +&key", route4me.DefaultTimeout, fixture.base)
	service.Client.Client.Transport = fixture
	result, err := service.DuplicateRoutes([]string{"route-a", "route-b"})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(result.Status, result.RouteIDs)
	// Output: true [new-a new-b]
}

func ExampleService_MergeRoutesJSON() {
	service, fixture := newRouteJSONFixture(true, `["route-a","route-b"]`, `{"success":true,"optimization_problem_id":"problem-new"}`)
	fixture.base = "https://api.route4me.com"
	service.Client = route4me.NewClientWithOptions("synthetic +&key", route4me.DefaultTimeout, fixture.base)
	service.Client.Client.Transport = fixture
	result, err := service.MergeRoutesJSON([]string{"route-a", "route-b"})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(result.Success, result.OptimizationProblemID)
	// Output: true problem-new
}

type duplicatePOSTFixture struct {
	*routeGeometryFixture
	id string
}

func (fixture *duplicatePOSTFixture) RoundTrip(request *http.Request) (*http.Response, error) {
	fixture.calls++
	if fixture.calls != 1 || request.Method != http.MethodPost || request.URL.Scheme+"://"+request.URL.Host+request.URL.Path != fixture.base+"/actions/duplicate_route.php" || request.URL.Fragment != "" ||
		!reflect.DeepEqual(request.URL.Query(), url.Values{"api_key": {"synthetic +&key"}, "route_id": {fixture.id}, "to": {"none"}}) ||
		request.Body != nil || request.ContentLength != 0 || request.GetBody != nil || request.Header.Get("Accept") != "application/json" || request.Header.Get("Content-Type") != "application/json" || request.Header.Get("Authorization") != "" {
		return nil, errors.New("unexpected bodyless duplicate POST")
	}
	if fixture.err != nil {
		return nil, fixture.err
	}
	return &http.Response{StatusCode: fixture.status, Header: fixture.headers, Body: fixture.body, Request: request}, nil
}

func newDuplicatePOSTFixture(id, response string) (*routing.Service, *duplicatePOSTFixture) {
	service, base := newRouteJSONFixture(false, "", response)
	fixture := &duplicatePOSTFixture{routeGeometryFixture: base, id: id}
	service.Client.Client.Transport = fixture
	return service, fixture
}

func TestRouteJSONOperationDuplicatePOST(t *testing.T) {
	for _, id := range []string{"", "route-a", " route+&/?=é "} {
		for _, success := range []bool{false, true} {
			for _, problemID := range []string{"", "problem-new"} {
				body := fmt.Sprintf(`{"success":%t,"optimization_problem_id":%q,"future":9007199254740993}`, success, problemID)
				service, fixture := newDuplicatePOSTFixture(id, body)
				client := service.Client.Client
				result, err := service.DuplicateRoutePOST(id)
				if (success && err != nil) || (!success && !errors.Is(err, utils.ErrOperationFailed)) || result == nil || result.Success != success || result.OptimizationProblemID != problemID || string(result.Body) != body || result.StatusCode != 200 || fixture.calls != 1 || !fixture.body.closed {
					t.Fatal("bodyless duplication acknowledgment changed or performed a lookup")
				}
				result.Headers.Set("X-Synthetic", "changed")
				if service.Client.Client != client || client.Transport != fixture || client.Timeout != 11*time.Second || fixture.headers.Get("X-Synthetic") != "original" {
					t.Fatal("bodyless duplication mutated the client or shared headers")
				}
			}
		}
	}
	for _, body := range []string{`null`, `[]`, `{}`, `{"success":null,"optimization_problem_id":"x"}`, `{"success":true,"optimization_problem_id":null}`, `{"success":true,"optimization_problem_id":42}`, `{"success":1,"optimization_problem_id":"x"}`} {
		service, fixture := newDuplicatePOSTFixture("route-a", body)
		result, err := service.DuplicateRoutePOST("route-a")
		if err == nil || result == nil || string(result.Body) != body || fixture.calls != 1 || !fixture.body.closed {
			t.Fatal("invalid duplicate POST acknowledgment accepted")
		}
	}
}

func TestRouteJSONOperationDuplicatePOSTErrors(t *testing.T) {
	for _, failure := range []string{"transport", "read", "http-read", "400", "307", "308"} {
		t.Run(failure, func(t *testing.T) {
			service, fixture := newDuplicatePOSTFixture("route-a", "partial")
			cause := errors.New("synthetic secret detail")
			switch failure {
			case "transport":
				fixture.err = cause
			case "400", "http-read":
				fixture.status = 400
			case "307":
				fixture.status = 307
			case "308":
				fixture.status = 308
			}
			if failure == "read" || failure == "http-read" {
				fixture.body.Reader = io.MultiReader(strings.NewReader("partial"), noteReadFailure{})
			}
			fixture.headers.Set("Location", "https://elsewhere.invalid/duplicate")
			redirects := 0
			policy := errors.New("original redirect policy")
			service.Client.Client.CheckRedirect = func(*http.Request, []*http.Request) error { redirects++; return policy }
			result, err := service.DuplicateRoutePOST("route-a")
			if err == nil || fixture.calls != 1 || redirects != 0 || service.Client.Client.CheckRedirect(nil, nil) != policy || redirects != 1 || strings.Contains(err.Error(), "synthetic") || strings.Contains(err.Error(), "api_key") || strings.Contains(err.Error(), "partial") {
				t.Fatal("duplicate POST error replayed, changed policy or leaked details")
			}
			if failure == "transport" {
				if result != nil || !errors.Is(err, cause) {
					t.Fatal("transport failure cause lost")
				}
				return
			}
			if result == nil || string(result.Body) != "partial" || result.StatusCode != fixture.status || result.Headers.Get("Location") == "" || !fixture.body.closed {
				t.Fatal("duplicate POST partial response or closure lost")
			}
			if failure == "read" || failure == "http-read" {
				if !errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, route4me.InvalidStatusCode) {
					t.Fatal("duplicate POST read error precedence changed")
				}
			} else if !errors.Is(err, route4me.InvalidStatusCode) {
				t.Fatal("duplicate POST HTTP failure lost")
			}
		})
	}
}

func ExampleService_DuplicateRoutePOST() {
	service, fixture := newDuplicatePOSTFixture("route-a", `{"success":true,"optimization_problem_id":"problem-new"}`)
	fixture.base = "https://api.route4me.com"
	service.Client = route4me.NewClientWithOptions("synthetic +&key", route4me.DefaultTimeout, fixture.base)
	service.Client.Client.Transport = fixture
	result, err := service.DuplicateRoutePOST("route-a")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(result.Success, result.OptimizationProblemID)
	// Output: true problem-new
}
