package detectedroutes_test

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
	"github.com/route4me/route4me-go-sdk/detectedroutes"
)

type responseBody struct {
	io.Reader
	closed bool
}

func (body *responseBody) Close() error { body.closed = true; return nil }

type transportFunc func(*http.Request) (*http.Response, error)

func (transport transportFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return transport(request)
}

type fixture struct {
	service *detectedroutes.Service
	calls   int
	body    *responseBody
	header  http.Header
	err     error
}

// This transport accepts one exact synthetic request and never uses a network.
func newFixture(baseURL, path string, query url.Values, status int, response string) *fixture {
	const apiKey = "synthetic +&? key"
	fixture := &fixture{
		body:   &responseBody{Reader: strings.NewReader(response)},
		header: http.Header{"X-Synthetic": {"first", "second"}},
	}
	if baseURL == "" {
		fixture.service = detectedroutes.NewService(apiKey)
		baseURL = detectedroutes.BaseURL
	} else {
		fixture.service = detectedroutes.NewServiceWithOptions(apiKey, 9*time.Second, baseURL)
	}
	expected, err := url.Parse(baseURL)
	if err != nil {
		panic(err)
	}
	wantQuery := url.Values{"api_key": {apiKey}}
	for key, values := range query {
		wantQuery[key] = append([]string(nil), values...)
	}
	fixture.service.Client.Client.Transport = transportFunc(func(request *http.Request) (*http.Response, error) {
		fixture.calls++
		if fixture.calls != 1 || request.Method != http.MethodGet || request.Body != nil || request.ContentLength != 0 ||
			request.URL.Scheme != expected.Scheme || request.URL.Host != expected.Host || request.URL.EscapedPath() != expected.EscapedPath()+path ||
			!reflect.DeepEqual(request.URL.Query(), wantQuery) || request.Header.Get("Accept") != "application/json" ||
			request.Header.Get("Authorization") != "" || request.Header.Get("x-auth-token") != "" || request.Header.Get("Content-Type") != "" {
			return nil, errors.New("unexpected detected-route request")
		}
		if fixture.err != nil {
			return nil, fixture.err
		}
		return &http.Response{StatusCode: status, Body: fixture.body, Header: fixture.header, Request: request}, nil
	})
	return fixture
}

func TestOADetectedRoutesRequests(t *testing.T) {
	zero, large, negative := json.Number("0"), json.Number("1844674407370955161600000"), json.Number("-1844674407370955161600000")
	for _, baseURL := range []string{"", "https://example.invalid/custom"} {
		for _, tc := range []struct {
			name, path string
			query      url.Values
			call       func(*detectedroutes.Service) (*detectedroutes.Response, error)
		}{
			{"get-omitted", "/api/v1/audit/members/0/detected-routes/0", nil, func(s *detectedroutes.Service) (*detectedroutes.Response, error) {
				return s.Get("0", "0", nil)
			}},
			{"get-empty-query", "/api/v1/audit/members/1/detected-routes/2", nil, func(s *detectedroutes.Service) (*detectedroutes.Response, error) {
				return s.Get("1", "2", &detectedroutes.Query{})
			}},
			{"get-opaque-id", "/api/v1/audit/members/1/detected-routes/abcdef", nil, func(s *detectedroutes.Service) (*detectedroutes.Response, error) {
				return s.Get("1", "abcdef", nil)
			}},
			{"get-escaped-id", "/api/v1/audit/members/1/detected-routes/route%20%2F%3F%23%25+", nil, func(s *detectedroutes.Service) (*detectedroutes.Response, error) {
				return s.Get("1", "route /?#%+", nil)
			}},
			{"get-from-only", "/api/v1/audit/members/1/detected-routes/2", url.Values{"timestamp_from": {"0"}}, func(s *detectedroutes.Service) (*detectedroutes.Response, error) {
				return s.Get("1", "2", &detectedroutes.Query{TimestampFrom: &zero})
			}},
			{"get-to-only", "/api/v1/audit/members/1/detected-routes/2", url.Values{"timestamp_to": {"0"}}, func(s *detectedroutes.Service) (*detectedroutes.Response, error) {
				return s.Get("1", "2", &detectedroutes.Query{TimestampTo: &zero})
			}},
			{"get-wide", "/api/v1/audit/members/1844674407370955161600000/detected-routes/-1844674407370955161600000", url.Values{"timestamp_from": {large.String()}, "timestamp_to": {negative.String()}}, func(s *detectedroutes.Service) (*detectedroutes.Response, error) {
				return s.Get(large, negative.String(), &detectedroutes.Query{TimestampFrom: &large, TimestampTo: &negative})
			}},
			{"list-zero", "/api/v1/audit/members/0/detected-routes", url.Values{"timestamp_from": {"0"}, "timestamp_to": {"0"}}, func(s *detectedroutes.Service) (*detectedroutes.Response, error) {
				return s.List("0", &detectedroutes.Query{TimestampFrom: &zero, TimestampTo: &zero})
			}},
			{"list-wide", "/api/v1/audit/members/1844674407370955161600000/detected-routes", url.Values{"timestamp_from": {negative.String()}, "timestamp_to": {large.String()}}, func(s *detectedroutes.Service) (*detectedroutes.Response, error) {
				return s.List(large, &detectedroutes.Query{TimestampFrom: &negative, TimestampTo: &large})
			}},
		} {
			t.Run(tc.name+baseURL, func(t *testing.T) {
				fixture := newFixture(baseURL, tc.path, tc.query, 200, `{"data":[]}`)
				client, transport := fixture.service.Client.Client, fixture.service.Client.Client.Transport
				client.CheckRedirect = func(*http.Request, []*http.Request) error { return nil }
				redirectPolicy := reflect.ValueOf(client.CheckRedirect).Pointer()
				result, err := tc.call(fixture.service)
				if err != nil || result == nil || string(result.Body) != `{"data":[]}` || fixture.calls != 1 || !fixture.body.closed {
					t.Fatalf("request failed: %v", err)
				}
				wantTimeout := 9 * time.Second
				if baseURL == "" {
					wantTimeout = route4me.DefaultTimeout
				}
				if fixture.service.Client.Client != client || client.Timeout != wantTimeout || reflect.ValueOf(client.Transport).Pointer() != reflect.ValueOf(transport).Pointer() || reflect.ValueOf(client.CheckRedirect).Pointer() != redirectPolicy {
					t.Fatal("configured client changed")
				}
			})
		}
	}
	if zero != "0" || large != "1844674407370955161600000" || negative != "-1844674407370955161600000" {
		t.Fatal("query values changed")
	}
}

func callOperation(service *detectedroutes.Service, list bool) (*detectedroutes.Response, error) {
	if !list {
		return service.Get("1", "2", nil)
	}
	zero := json.Number("0")
	return service.List("1", &detectedroutes.Query{TimestampFrom: &zero, TimestampTo: &zero})
}

func operationFixture(list bool, status int, response string) *fixture {
	if list {
		return newFixture("https://example.invalid", "/api/v1/audit/members/1/detected-routes", url.Values{"timestamp_from": {"0"}, "timestamp_to": {"0"}}, status, response)
	}
	return newFixture("https://example.invalid", "/api/v1/audit/members/1/detected-routes/2", nil, status, response)
}

func TestOADetectedRoutesResponses(t *testing.T) {
	const rows = " {\"data\":[{\"internal_route_id\":\"1844674407370955161600000\",\"route_time\":9007199254740993,\"trip_distance\":0.1234567890123456789,\"is_eligible\":false,\"future\":null},{\"detected_route_id\":\"second\",\"match_timestamp\":null}],\"metadata\":{\"future\":true}}\n"
	for _, list := range []bool{false, true} {
		for _, body := range []string{rows, `{"data":[]}`, `{"data":null}`, `null`, "", "\x00non-JSON\xff"} {
			fixture := operationFixture(list, 200, body)
			result, err := callOperation(fixture.service, list)
			if err != nil || result == nil || result.StatusCode != 200 || string(result.Body) != body || fixture.calls != 1 || !fixture.body.closed {
				t.Fatalf("response changed: %v", err)
			}
			fixture.header["X-Synthetic"][0] = "changed"
			if !reflect.DeepEqual(result.Header.Values("X-Synthetic"), []string{"first", "second"}) {
				t.Fatal("headers share transport storage")
			}
			result.Header.Set("Other", "changed")
			if fixture.header.Get("Other") != "" {
				t.Fatal("caller header changed transport storage")
			}
		}
	}
}

type failureReader struct{ cause error }

func (reader failureReader) Read([]byte) (int, error) { return 0, reader.cause }

func TestOADetectedRoutesStatusAndErrors(t *testing.T) {
	for _, list := range []bool{false, true} {
		for _, status := range []int{200, 201, 204, 299, 302, 307, 308, 400, 500} {
			fixture := operationFixture(list, status, "opaque response")
			fixture.header.Set("Location", "https://provider.invalid/do-not-follow")
			redirectCalls := 0
			fixture.service.Client.Client.CheckRedirect = func(*http.Request, []*http.Request) error { redirectCalls++; return nil }
			result, err := callOperation(fixture.service, list)
			if result == nil || result.StatusCode != status || string(result.Body) != "opaque response" || result.Header.Get("Location") != "https://provider.invalid/do-not-follow" || fixture.calls != 1 || !fixture.body.closed || redirectCalls != 0 {
				t.Fatal("status response lost or followed")
			}
			if status >= 200 && status < 300 {
				if err != nil {
					t.Fatal(err)
				}
			} else if !errors.Is(err, route4me.InvalidStatusCode) {
				t.Fatal("non-success status not reported")
			}
		}
		for _, status := range []int{200, 500} {
			fixture := operationFixture(list, status, "partial")
			readErr := errors.New("synthetic-private-read-error")
			fixture.body.Reader = io.MultiReader(fixture.body.Reader, failureReader{readErr})
			result, err := callOperation(fixture.service, list)
			if result == nil || string(result.Body) != "partial" || result.StatusCode != status || !errors.Is(err, readErr) || fixture.calls != 1 || !fixture.body.closed || err.Error() != "detectedroutes: OA request failed" {
				t.Fatal("read failure not preserved safely")
			}
		}
		fixture := operationFixture(list, 200, "")
		fixture.err = context.DeadlineExceeded
		result, err := callOperation(fixture.service, list)
		var timeout interface{ Timeout() bool }
		if result != nil || !errors.Is(err, context.DeadlineExceeded) || !errors.As(err, &timeout) || !timeout.Timeout() || fixture.calls != 1 || err.Error() != "detectedroutes: OA request failed" {
			t.Fatal("transport cause or timeout lost")
		}
	}
}

func TestOADetectedRoutesValidation(t *testing.T) {
	zero := json.Number("0")
	fixture := operationFixture(false, 200, "")
	service := fixture.service
	for _, invalid := range []json.Number{"", "-", "+1", "01", "-01", "1.0", "1e3", " 1", "1 ", "null", "true", `"1"`, ".", "..", "1/2", "1?api_key=other"} {
		calls := []func() (*detectedroutes.Response, error){
			func() (*detectedroutes.Response, error) {
				return service.Get(invalid, "2", nil)
			},
			func() (*detectedroutes.Response, error) {
				return service.Get("1", "2", &detectedroutes.Query{TimestampFrom: &invalid})
			},
			func() (*detectedroutes.Response, error) {
				return service.Get("1", "2", &detectedroutes.Query{TimestampTo: &invalid})
			},
			func() (*detectedroutes.Response, error) {
				return service.List(invalid, &detectedroutes.Query{TimestampFrom: &zero, TimestampTo: &zero})
			},
			func() (*detectedroutes.Response, error) {
				return service.List("1", &detectedroutes.Query{TimestampFrom: &zero, TimestampTo: &invalid})
			},
		}
		for _, call := range calls {
			if result, err := call(); result != nil || err == nil || fixture.calls != 0 {
				t.Fatal("invalid integer reached transport")
			}
		}
	}
	for _, id := range []string{"", ".", ".."} {
		if result, err := service.Get("1", id, nil); result != nil || err == nil || fixture.calls != 0 {
			t.Fatal("invalid internal route ID reached transport")
		}
	}
	for _, query := range []*detectedroutes.Query{nil, {}, {TimestampFrom: &zero}, {TimestampTo: &zero}} {
		if result, err := service.List("1", query); result != nil || err == nil || fixture.calls != 0 {
			t.Fatal("missing required timestamp reached transport")
		}
	}
	service.Client.APIKey = ""
	for _, list := range []bool{false, true} {
		if result, err := callOperation(service, list); result != nil || err == nil || fixture.calls != 0 {
			t.Fatal("missing API key reached transport")
		}
	}
	service.Client.APIKey = "synthetic key"
	service.Client.BaseURL = ":invalid-synthetic-private-url"
	if result, err := service.Get("1", "2", nil); result != nil || err == nil || fixture.calls != 0 || err.Error() != "detectedroutes: OA request failed" {
		t.Fatal("invalid URL reached transport or was logged")
	}
}

func ExampleService_Get() {
	// The transport is entirely in memory; the response contains synthetic data.
	fixture := newFixture("", "/api/v1/audit/members/1/detected-routes/2", nil, 200, `{"data":[{"internal_route_id":"2","route_name":"Synthetic route"}]}`)
	response, err := fixture.service.Get("1", "2", nil)
	if err != nil {
		fmt.Println("route read failed:", err)
		return
	}
	var result struct {
		Data []json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(response.Body, &result); err != nil {
		fmt.Println("response decoding failed:", err)
		return
	}
	fmt.Println(response.StatusCode, len(result.Data))
	// Output: 200 1
}

func ExampleService_List() {
	from, to := json.Number("0"), json.Number("100")
	fixture := newFixture("", "/api/v1/audit/members/1/detected-routes", url.Values{"timestamp_from": {"0"}, "timestamp_to": {"100"}}, 200, `{"data":[{"internal_route_id":"2"},{"internal_route_id":"3"}]}`)
	response, err := fixture.service.List("1", &detectedroutes.Query{TimestampFrom: &from, TimestampTo: &to})
	if err != nil {
		fmt.Println("route list failed:", err)
		return
	}
	var result struct {
		Data []json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(response.Body, &result); err != nil {
		fmt.Println("response decoding failed:", err)
		return
	}
	fmt.Println(response.StatusCode, len(result.Data))
	// Output: 200 2
}
