package routing_test

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/routing"
)

type routeDataBody struct {
	io.Reader
	closed bool
}

func (b *routeDataBody) Close() error { b.closed = true; return nil }

type routeDataFixture struct {
	host, path, key string
	status          int
	header          http.Header
	body            *routeDataBody
	cause           error
	calls           int
}

func (f *routeDataFixture) RoundTrip(r *http.Request) (*http.Response, error) {
	f.calls++
	if f.calls != 1 || r.Method != http.MethodGet || r.URL.Scheme != "https" || r.URL.Host != f.host || r.URL.EscapedPath() != f.path || r.URL.RawQuery != "api_key="+url.QueryEscape(f.key) || r.URL.Fragment != "" {
		panic("unexpected synthetic route-data request")
	}
	if r.Body != nil || r.GetBody != nil || r.ContentLength != 0 || r.Header.Get("Content-Type") != "" || r.Header.Get("Accept") != "application/json" || r.Header.Get("Authorization") != "" || len(r.Header) != 1 {
		panic("unexpected synthetic route-data body or headers")
	}
	if f.cause != nil {
		return nil, f.cause
	}
	return &http.Response{StatusCode: f.status, Header: f.header, Body: f.body, Request: r}, nil
}

func newRouteDataFixture(path, body string) (*routing.OAService, *routeDataFixture) {
	f := &routeDataFixture{
		host: "route-data.invalid", path: "/custom/api/v1/route-data-proxy/" + path,
		key: "synthetic +&?=雪", status: http.StatusOK,
		header: http.Header{"Content-Type": {"application/json"}, "X-Synthetic": {"one", "two"}},
		body:   &routeDataBody{Reader: strings.NewReader(body)},
	}
	s := routing.NewOAServiceWithOptions(f.key, 7*time.Second, "https://route-data.invalid/custom")
	s.Client.Client.Transport = f
	return s, f
}

var routeDataOperations = []struct {
	name, prefix, body string
	call               func(*routing.OAService, string) (*routing.RouteDataResponse, error)
}{
	{"route", "", `{"route_id":"synthetic","member_id":9007199254740993,"addresses":[{"lat":0,"lng":1.1234567890123456789,"is_depot":true}],"unknown":null}`, (*routing.OAService).GetRouteData},
	{"actual", "actual/", `{"addresses":[{"route_destination_id":9007199254740993,"is_depot":1}],"vehicle":{"member_id":"9007199254740993"},"raw_track":[{"latitude":0,"longitude":0,"timestamp":9007199254740993}]}`, (*routing.OAService).GetActualRouteData},
	{"combined", "combined/", `{"data":{"routes":{},"depots":[],"savings":{"unknown":0}},"metadata":{"analyzed_route_id":"synthetic","origin_route_id":null,"is_round_trip":false,"links":{"next":"https://never-follow.invalid/"}}}`, (*routing.OAService).GetCombinedRouteData},
}

func TestOARouteDataRequests(t *testing.T) {
	for _, operation := range routeDataOperations {
		t.Run(operation.name, func(t *testing.T) {
			for _, id := range []struct{ value, escaped string }{
				{"path/id ?#%雪", "path%2Fid%20%3F%23%25%E9%9B%AA"},
				{"0009007199254740993", "0009007199254740993"},
			} {
				s, f := newRouteDataFixture(operation.prefix+id.escaped, operation.body)
				client := s.Client.Client
				redirects := 0
				client.CheckRedirect = func(*http.Request, []*http.Request) error { redirects++; return nil }
				got, err := operation.call(s, id.value)
				if err != nil || got == nil || string(got.Body) != operation.body || f.calls != 1 || !f.body.closed {
					t.Fatal("route-data request or response failed")
				}
				if s.Client.Client != client || client.Transport != f || client.Timeout != 7*time.Second || s.Client.BaseURL != "https://route-data.invalid/custom" || s.Client.APIKey != f.key {
					t.Fatal("configured client was modified")
				}
				if redirects != 0 || client.CheckRedirect(nil, nil) != nil || redirects != 1 {
					t.Fatal("caller redirect policy was changed")
				}
			}
		})
	}
	t.Run("default constructor", func(t *testing.T) {
		s := routing.NewOAService("synthetic-key")
		_, f := newRouteDataFixture("synthetic", `{}`)
		f.host, f.path, f.key = "oa.route4me.com", "/api/v1/route-data-proxy/synthetic", "synthetic-key"
		s.Client.Client.Transport = f
		if s.Client.BaseURL != routing.OABaseURL || s.Client.Client.Timeout != route4me.DefaultTimeout || s.Client.Client == routing.NewOAService("synthetic-key").Client.Client {
			t.Fatal("constructor host, timeout or isolation changed")
		}
		if _, err := s.GetRouteData("synthetic"); err != nil || f.calls != 1 || !f.body.closed {
			t.Fatal("default host request failed")
		}
	})
}

func TestOARouteDataResponses(t *testing.T) {
	for _, operation := range routeDataOperations {
		t.Run(operation.name, func(t *testing.T) {
			for _, status := range []int{200, 201, 204, 299, 301, 302, 307, 308, 400, 401, 500} {
				s, f := newRouteDataFixture(operation.prefix+"synthetic", operation.body)
				f.status = status
				f.header.Set("Location", "https://never-follow.invalid/")
				got, err := operation.call(s, "synthetic")
				if (err == nil) != (status >= 200 && status < 300) || (err != nil && !errors.Is(err, route4me.InvalidStatusCode)) {
					t.Fatalf("unexpected status classification for %d", status)
				}
				if got == nil || got.StatusCode != status || string(got.Body) != operation.body || got.Header.Get("Location") != "https://never-follow.invalid/" || f.calls != 1 || !f.body.closed {
					t.Fatal("status, body or headers lost; redirect followed")
				}
				f.header["X-Synthetic"][0] = "changed"
				if got.Header["X-Synthetic"][0] != "one" {
					t.Fatal("response headers share backing storage")
				}
			}
			for _, body := range []string{"", "null", "{", "plain text", "\x00\xff", `{"status":false,"unknown":184467440737095516160}`} {
				s, f := newRouteDataFixture(operation.prefix+"synthetic", body)
				f.header.Set("Content-Type", "text/plain")
				got, err := operation.call(s, "synthetic")
				if err != nil || got == nil || string(got.Body) != body || got.Header.Get("Content-Type") != "text/plain" || !f.body.closed {
					t.Fatal("raw response was interpreted or changed")
				}
			}
		})
	}
}

type routeDataReadError struct{ cause error }

func (r routeDataReadError) Read([]byte) (int, error) { return 0, r.cause }

type routeDataTimeout struct{}

func (routeDataTimeout) Error() string { return "synthetic transport failure" }
func (routeDataTimeout) Timeout() bool { return true }

func TestOARouteDataErrors(t *testing.T) {
	for _, operation := range routeDataOperations {
		t.Run(operation.name, func(t *testing.T) {
			for _, status := range []int{200, 500} {
				s, f := newRouteDataFixture(operation.prefix+"synthetic", "")
				cause := errors.New("synthetic-private-read-error")
				f.status = status
				f.body.Reader = io.MultiReader(strings.NewReader("partial"), routeDataReadError{cause})
				got, err := operation.call(s, "synthetic")
				if got == nil || got.StatusCode != status || string(got.Body) != "partial" || !f.body.closed || !errors.Is(err, cause) || errors.Is(err, route4me.InvalidStatusCode) || strings.Contains(err.Error(), cause.Error()) {
					t.Fatal("partial read cause, bytes or error privacy lost")
				}
			}
			s, f := newRouteDataFixture(operation.prefix+"synthetic", "")
			cause := routeDataTimeout{}
			f.cause = cause
			got, err := operation.call(s, "synthetic")
			var timeout interface{ Timeout() bool }
			var requestError *url.Error
			if got != nil || !errors.Is(err, cause) || !errors.As(err, &timeout) || !timeout.Timeout() || !errors.As(err, &requestError) || f.calls != 1 || strings.Contains(err.Error(), "api_key") || strings.Contains(err.Error(), "synthetic") {
				t.Fatal("transport cause, timeout or safe error lost")
			}
		})
	}
}

func TestOARouteDataValidation(t *testing.T) {
	for _, operation := range routeDataOperations {
		t.Run(operation.name, func(t *testing.T) {
			for _, id := range []string{"", ".", ".."} {
				s, f := newRouteDataFixture("unused", "")
				if got, err := operation.call(s, id); got != nil || err == nil || f.calls != 0 {
					t.Fatal("invalid ID reached transport")
				}
			}
			s, f := newRouteDataFixture("unused", "")
			s.Client.APIKey = ""
			if got, err := operation.call(s, "synthetic"); got != nil || err == nil || f.calls != 0 {
				t.Fatal("missing API key reached transport")
			}
			s.Client.APIKey = "synthetic"
			s.Client.BaseURL = "://synthetic-private-invalid-host"
			if got, err := operation.call(s, "synthetic"); got != nil || err == nil || f.calls != 0 || errors.Unwrap(err) == nil || strings.Contains(err.Error(), "synthetic") {
				t.Fatal("invalid URL reached transport or appeared in the error message")
			}
		})
	}
}

func ExampleOAService_GetRouteData() {
	// The transport serves only synthetic data, with no provider connection.
	s, _ := newRouteDataFixture("example-route", `{"route_id":"example-route","addresses":[]}`)
	result, err := s.GetRouteData("example-route")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(result.StatusCode, string(result.Body))
	// Output: 200 {"route_id":"example-route","addresses":[]}
}

func ExampleOAService_GetActualRouteData() {
	// Actual and combined resources use an analyzed-route ID.
	s, _ := newRouteDataFixture("actual/example-analysis", `{"addresses":[],"raw_track":[],"trip_time":0}`)
	result, err := s.GetActualRouteData("example-analysis")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(result.StatusCode, string(result.Body))
	// Output: 200 {"addresses":[],"raw_track":[],"trip_time":0}
}

func ExampleOAService_GetCombinedRouteData() {
	s, _ := newRouteDataFixture("combined/example-analysis", `{"data":{"routes":{},"depots":[],"savings":{}},"metadata":{"analyzed_route_id":"example-analysis"}}`)
	result, err := s.GetCombinedRouteData("example-analysis")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(result.StatusCode, string(result.Body))
	// Output: 200 {"data":{"routes":{},"depots":[],"savings":{}},"metadata":{"analyzed_route_id":"example-analysis"}}
}
