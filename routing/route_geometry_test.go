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

type routeGeometryFixture struct {
	base, method, payload string
	path                  string
	query                 url.Values
	status, calls         int
	headers               http.Header
	body                  *noteFileReader
	err                   error
}

func (fixture *routeGeometryFixture) RoundTrip(request *http.Request) (*http.Response, error) {
	fixture.calls++
	path := fixture.path
	if path == "" {
		path = "/api.v4/route.php"
	}
	if request.Method != fixture.method || request.URL.Scheme+"://"+request.URL.Host+request.URL.Path != fixture.base+path || request.URL.Fragment != "" || !reflect.DeepEqual(request.URL.Query(), fixture.query) || request.Header.Get("Accept") != "application/json" || request.Header.Get("Authorization") != "" || request.GetBody != nil {
		return nil, errors.New("unexpected synthetic route geometry request")
	}
	if fixture.method == http.MethodGet || fixture.method == http.MethodDelete {
		if request.Body != nil || request.ContentLength != 0 || request.Header.Get("Content-Type") != "" {
			return nil, errors.New("unexpected synthetic GET body")
		}
	} else {
		if request.Body == nil || request.Header.Get("Content-Type") != "application/json" {
			return nil, errors.New("missing synthetic JSON body")
		}
		body, err := io.ReadAll(request.Body)
		request.Body.Close()
		if err != nil || request.ContentLength != int64(len(body)) || string(body) != fixture.payload {
			return nil, errors.New("synthetic route parameters changed")
		}
	}
	if fixture.err != nil {
		return nil, fixture.err
	}
	return &http.Response{StatusCode: fixture.status, Header: fixture.headers, Body: fixture.body, Request: request}, nil
}

func newRouteGeometryFixture(method, payload, response string) (*routing.Service, *routeGeometryFixture) {
	fixture := &routeGeometryFixture{
		base: "https://example.invalid/prefix", method: method, payload: payload,
		query:  url.Values{"api_key": {"synthetic +&key"}, "route_id": {"synthetic +/?=route"}},
		status: http.StatusOK, headers: http.Header{"Content-Type": {"application/json"}, "X-Synthetic": {"original"}},
		body: &noteFileReader{Reader: strings.NewReader(response)},
	}
	if method == http.MethodGet {
		fixture.query.Set("route_path_output", "Points")
		fixture.query.Set("compress_path_points", "true")
	} else {
		fixture.query.Set("recompute_directions", "1")
	}
	client := route4me.NewClientWithOptions("synthetic +&key", 11*time.Second, fixture.base)
	client.Client.Transport = fixture
	return &routing.Service{Client: client}, fixture
}

func TestRouteGeometryRequests(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodPut} {
		for _, base := range []string{"https://api.route4me.com", "https://example.invalid/prefix"} {
			t.Run(method+base, func(t *testing.T) {
				parameters := json.RawMessage(`{"member_id":9007199254740993,"route_time":0,"rt":false,"route_name":""}`)
				before := string(parameters)
				service, fixture := newRouteGeometryFixture(method, `{"parameters":`+before+`}`, `{"route_id":"synthetic-response"}`)
				fixture.base, service.Client.BaseURL = base, base
				client := service.Client.Client
				jar, _ := cookiejar.New(nil)
				client.Jar = jar
				redirects := 0
				client.CheckRedirect = func(*http.Request, []*http.Request) error { redirects++; return nil }
				policy := reflect.ValueOf(client.CheckRedirect).Pointer()
				var err error
				if method == http.MethodGet {
					_, err = service.GetCompressedRoutePath("synthetic +/?=route")
				} else {
					_, err = service.RecomputeRouteDirections("synthetic +/?=route", parameters)
				}
				if err != nil || fixture.calls != 1 || !fixture.body.closed || string(parameters) != before {
					t.Fatalf("route geometry request/ownership changed: %v", err)
				}
				if service.Client.Client != client || client.Timeout != 11*time.Second || client.Transport != fixture || client.Jar != jar || reflect.ValueOf(client.CheckRedirect).Pointer() != policy || redirects != 0 || service.Client.BaseURL != base {
					t.Fatal("configured HTTP client changed")
				}
			})
		}
	}
	service, fixture := newRouteGeometryFixture(http.MethodPut, `{"parameters":{}}`, `{}`)
	if _, err := service.RecomputeRouteDirections("synthetic +/?=route", json.RawMessage(`{}`)); err != nil || fixture.calls != 1 || !fixture.body.closed {
		t.Fatal("explicit empty parameters changed")
	}
}

func TestRouteGeometryResponses(t *testing.T) {
	body := `{"route_id":"synthetic-response","path":"opaque\\compressed\u0000path","addresses":[{"route_destination_id":9007199254740993,"path_to_next":"first"},{"route_destination_id":"9007199254740995","path_to_next":""},{"path_to_next":null}],"unknown":{"number":184467440737095516160}}`
	service, fixture := newRouteGeometryFixture(http.MethodGet, "", body)
	result, err := service.GetCompressedRoutePath("synthetic +/?=route")
	if err != nil || result == nil || result.ID != "synthetic-response" || result.Path == nil || *result.Path != "opaque\\compressed\x00path" || len(result.Addresses) != 3 || result.Addresses[0].ID.String() != "9007199254740993" || result.Addresses[1].ID.String() != "9007199254740995" || *result.Addresses[0].PathToNext != "first" || *result.Addresses[1].PathToNext != "" || result.Addresses[2].PathToNext != nil || string(result.Body) != body || result.StatusCode != 200 || !fixture.body.closed {
		t.Fatalf("compressed string/ID response changed: %v", err)
	}
	fixture.headers.Set("X-Synthetic", "mutated")
	result.Body[0] = ' '
	if result.Header.Get("X-Synthetic") != "original" || result.ID != "synthetic-response" || *result.Path != "opaque\\compressed\x00path" {
		t.Fatal("compressed response ownership changed")
	}
	for _, body := range []string{`{"path":null,"addresses":null}`, `{"path":"","addresses":[]}`, `{}`} {
		service, _ = newRouteGeometryFixture(http.MethodGet, "", body)
		result, err = service.GetCompressedRoutePath("synthetic +/?=route")
		if err != nil || (result.Path != nil) != strings.Contains(body, `"path":""`) || (result.Addresses != nil) != strings.Contains(body, `[]`) {
			t.Fatal("absent/null/empty compressed geometry changed")
		}
	}
	body = `{"route_id":"synthetic-updated","member_id":9007199254740993,"parameters":{"route_name":"Synthetic"},"addresses":[{"route_destination_id":"9007199254740995"}],"extra":{"exact":184467440737095516160}}`
	service, fixture = newRouteGeometryFixture(http.MethodPut, `{"parameters":{"member_id":9007199254740993}}`, body)
	updated, err := service.RecomputeRouteDirections("synthetic +/?=route", json.RawMessage(`{"member_id":9007199254740993}`))
	if err != nil || updated == nil || updated.Route == nil || updated.Route.ID != "synthetic-updated" || updated.Route.MemberID != 9007199254740993 || updated.Route.Parameters.Name != "Synthetic" || updated.Route.Addresses[0].RouteDestinationID.String() != "9007199254740995" || string(updated.Body) != body || updated.StatusCode != 200 || !fixture.body.closed {
		t.Fatalf("updated route response changed: %v", err)
	}
	updated.Body[0] = ' '
	if updated.Route.ID != "synthetic-updated" {
		t.Fatal("updated route aliases raw bytes")
	}
}

type geometryReadFailure struct{}

func (geometryReadFailure) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestRouteGeometryErrors(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodPut} {
		for _, failure := range []string{"transport", "read", "http-read", "201", "302", "307", "308", "404", "500", "json", "null", "array"} {
			t.Run(method+failure, func(t *testing.T) {
				service, fixture := newRouteGeometryFixture(method, `{"parameters":{}}`, `{}`)
				fixture.headers.Set("Location", "https://must-not-follow.invalid")
				switch failure {
				case "transport":
					fixture.err = context.DeadlineExceeded
				case "read", "http-read":
					fixture.body.Reader = io.MultiReader(strings.NewReader("partial"), geometryReadFailure{})
					if failure == "http-read" {
						fixture.status = 500
					}
				case "json":
					fixture.body.Reader = strings.NewReader(`{"route_id":`)
				case "null":
					fixture.body.Reader = strings.NewReader(`null`)
				case "array":
					fixture.body.Reader = strings.NewReader(`[]`)
				default:
					fmt.Sscan(failure, &fixture.status)
				}
				var err error
				if method == http.MethodGet {
					_, err = service.GetCompressedRoutePath("synthetic +/?=route")
				} else {
					_, err = service.RecomputeRouteDirections("synthetic +/?=route", json.RawMessage(`{}`))
				}
				if err == nil || fixture.calls != 1 || (failure != "transport" && !fixture.body.closed) || strings.Contains(err.Error(), "api_key") || strings.Contains(err.Error(), "synthetic +&key") {
					t.Fatal("failure, privacy, closure or single-request contract changed")
				}
				if failure == "transport" {
					var timeout interface{ Timeout() bool }
					if !errors.Is(err, context.DeadlineExceeded) || !errors.As(err, &timeout) || !timeout.Timeout() || fixture.body.closed {
						t.Fatal("transport cause changed")
					}
				} else if failure == "read" || failure == "http-read" {
					if !errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, route4me.InvalidStatusCode) {
						t.Fatal("read error precedence changed")
					}
				} else if failure == "json" {
					var syntax *json.SyntaxError
					if !errors.As(err, &syntax) {
						t.Fatal("JSON cause lost")
					}
				} else if failure != "null" && failure != "array" {
					var httpError *routing.RouteGeometryHTTPError
					if !errors.As(err, &httpError) || !errors.Is(err, route4me.InvalidStatusCode) || httpError.StatusCode != fixture.status || string(httpError.Body) != `{}` || httpError.Header.Get("Location") == "" {
						t.Fatal("HTTP response metadata lost")
					}
				}
			})
		}
	}
	service, fixture := newRouteGeometryFixture(http.MethodGet, "", `{"path":[]}`)
	if _, err := service.GetCompressedRoutePath("synthetic +/?=route"); err == nil || !fixture.body.closed {
		t.Fatal("point-array response silently interpreted as compressed text")
	}
}

func TestRouteGeometryValidation(t *testing.T) {
	service, fixture := newRouteGeometryFixture(http.MethodPut, "", "")
	if _, err := service.GetCompressedRoutePath(""); err == nil {
		t.Fatal("missing route ID accepted")
	}
	if _, err := service.RecomputeRouteDirections("", json.RawMessage(`{}`)); err == nil {
		t.Fatal("missing recompute route ID accepted")
	}
	for _, parameters := range []string{"", "null", "[]", "false", "1", `"text"`, "{", "{} trailing"} {
		if _, err := service.RecomputeRouteDirections("synthetic", json.RawMessage(parameters)); err == nil {
			t.Fatal("invalid parameters accepted")
		}
	}
	if fixture.calls != 0 {
		t.Fatal("invalid input reached transport")
	}
}

func ExampleService_GetCompressedRoutePath() {
	service, fixture := newRouteGeometryFixture(http.MethodGet, "", `{"route_id":"synthetic-route","path":"opaque-synthetic-path","addresses":[{"route_destination_id":701,"path_to_next":"opaque-synthetic-leg"}]}`)
	// Select the published host explicitly. This fixture still answers every
	// request in memory, with no provider call or geometry decoder.
	fixture.base, service.Client.BaseURL = "https://api.route4me.com", "https://api.route4me.com"
	result, err := service.GetCompressedRoutePath("synthetic +/?=route")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(*result.Path)
	fmt.Println(result.Addresses[0].ID, *result.Addresses[0].PathToNext)
	// Output:
	// opaque-synthetic-path
	// 701 opaque-synthetic-leg
}

func ExampleService_RecomputeRouteDirections() {
	service, fixture := newRouteGeometryFixture(http.MethodPut, `{"parameters":{"member_id":701}}`, `{"route_id":"synthetic-route","parameters":{"route_name":"Synthetic route"}}`)
	fixture.base, service.Client.BaseURL = "https://api.route4me.com", "https://api.route4me.com"
	// The parameters object is supplied by the caller; this synthetic PUT does
	// not send reoptimize, follow redirects, or submit another request.
	result, err := service.RecomputeRouteDirections("synthetic +/?=route", json.RawMessage(`{"member_id":701}`))
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(result.Route.ID, result.Route.Parameters.Name)
	// Output: synthetic-route Synthetic route
}
