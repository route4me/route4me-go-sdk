package depots_test

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/depots"
)

type depotTransport func(*http.Request) (*http.Response, error)

func (transport depotTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	return transport(request)
}

type depotBody struct {
	io.Reader
	closed bool
}

func (body *depotBody) Close() error { body.closed = true; return nil }

type depotFixture struct {
	service *depots.Service
	calls   int
	body    *depotBody
	header  http.Header
}

// The fixture accepts one exact synthetic request and never delegates to a network.
func newDepotFixture(baseURL, path string, query url.Values, status int, response []byte) *depotFixture {
	const apiKey = "synthetic +&? key"
	fixture := &depotFixture{
		body:   &depotBody{Reader: bytes.NewReader(response)},
		header: http.Header{"X-Synthetic": {"first", "second"}},
	}
	if baseURL == "" {
		fixture.service = depots.NewService(apiKey)
		baseURL = depots.BaseURL
	} else {
		fixture.service = depots.NewServiceWithOptions(apiKey, 7*time.Second, baseURL)
	}
	expected, err := url.Parse(baseURL)
	if err != nil {
		panic(err)
	}
	wantQuery := url.Values{"api_key": {apiKey}}
	for key, values := range query {
		wantQuery[key] = append([]string(nil), values...)
	}
	fixture.service.Client.Client.Transport = depotTransport(func(request *http.Request) (*http.Response, error) {
		fixture.calls++
		if fixture.calls != 1 || request.Method != http.MethodGet || request.URL.Scheme != expected.Scheme ||
			request.URL.Host != expected.Host || request.URL.EscapedPath() != expected.EscapedPath()+path ||
			!reflect.DeepEqual(request.URL.Query(), wantQuery) || request.ContentLength != 0 ||
			request.Header.Get("Accept") != "application/json" || request.Header.Get("Content-Type") != "" ||
			request.Header.Get("Authorization") != "" || request.Header.Get("x-auth-token") != "" {
			return nil, errors.New("unexpected depot request")
		}
		if request.Body != nil {
			defer request.Body.Close()
			sent, err := io.ReadAll(request.Body)
			if err != nil || len(sent) != 0 {
				return nil, errors.New("unexpected depot request body")
			}
		}
		return &http.Response{StatusCode: status, Header: fixture.header, Body: fixture.body, Request: request}, nil
	})
	return fixture
}

func TestOADepotRequests(t *testing.T) {
	empty, zero, special := "", "0", "algorithm +&?#/"
	for _, baseURL := range []string{"", "https://example.invalid/custom"} {
		for _, tc := range []struct {
			name, path string
			query      url.Values
			call       func(*depots.Service) (*depots.Response, error)
		}{
			{"get", "/api/v1/depot/synthetic", nil, func(s *depots.Service) (*depots.Response, error) { return s.Get("synthetic") }},
			{"escaped-id", "/api/v1/depot/a%2Fb%20%3F%23%25+", nil, func(s *depots.Service) (*depots.Response, error) { return s.Get("a/b ?#%+") }},
			{"list", "/api/v1/depot/", url.Values{"member_id": {"009007199254740993"}}, func(s *depots.Service) (*depots.Response, error) { return s.List("009007199254740993", nil) }},
			{"omitted-algorithm", "/api/v1/depot/", url.Values{"member_id": {"0"}}, func(s *depots.Service) (*depots.Response, error) { return s.List("0", &depots.ListOptions{}) }},
			{"empty-algorithm", "/api/v1/depot/", url.Values{"member_id": {"member"}, "algo_id": {""}}, func(s *depots.Service) (*depots.Response, error) {
				return s.List("member", &depots.ListOptions{AlgorithmID: &empty})
			}},
			{"zero-algorithm", "/api/v1/depot/", url.Values{"member_id": {"member"}, "algo_id": {"0"}}, func(s *depots.Service) (*depots.Response, error) {
				return s.List("member", &depots.ListOptions{AlgorithmID: &zero})
			}},
			{"escaped-query", "/api/v1/depot/", url.Values{"member_id": {"member +&?#/"}, "algo_id": {special}}, func(s *depots.Service) (*depots.Response, error) {
				return s.List("member +&?#/", &depots.ListOptions{AlgorithmID: &special})
			}},
		} {
			t.Run(tc.name+baseURL, func(t *testing.T) {
				fixture := newDepotFixture(baseURL, tc.path, tc.query, 200, []byte(`{"data":[]}`))
				client := fixture.service.Client.Client
				transport := client.Transport
				redirect := func(*http.Request, []*http.Request) error { return errors.New("caller redirect policy") }
				client.CheckRedirect = redirect
				result, err := tc.call(fixture.service)
				if err != nil || result == nil || result.StatusCode != 200 || string(result.Body) != `{"data":[]}` || fixture.calls != 1 || !fixture.body.closed {
					t.Fatalf("depot request failed: %v", err)
				}
				wantTimeout := 7 * time.Second
				if baseURL == "" {
					wantTimeout = route4me.DefaultTimeout
				}
				if fixture.service.Client.Client != client || client.Timeout != wantTimeout || reflect.ValueOf(client.Transport).Pointer() != reflect.ValueOf(transport).Pointer() || reflect.ValueOf(client.CheckRedirect).Pointer() != reflect.ValueOf(redirect).Pointer() {
					t.Fatal("caller client settings changed")
				}
			})
		}
	}
	if empty != "" || zero != "0" || special != "algorithm +&?#/" {
		t.Fatal("options changed")
	}
}

func TestOADepotResponseBytes(t *testing.T) {
	for _, tc := range []struct {
		name, response string
		list           bool
	}{
		{"single", " {\"data\":{\"detected_depot_id\":\"009007199254740993\",\"depot\":[{\"lat\":0.1234567890123456789,\"lng\":0}],\"future\":null},\"metadata\":{\"algo_params\":{\"precision\":9007199254740993}}}\n", false},
		{"list", `{"data":[{"detected_depot_id":9007199254740993,"depot":[],"polygon":null,"metadata":{"future":false}},{"detected_depot_id":"future-string"}],"future":[0]}`, true},
		{"empty-list", `{"data":[]}`, true},
		{"null", `null`, false},
		{"empty-body", "", false},
		{"non-json", "\x00not JSON\xff", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path, query := "/api/v1/depot/synthetic", url.Values(nil)
			if tc.list {
				path, query = "/api/v1/depot/", url.Values{"member_id": {"member"}}
			}
			fixture := newDepotFixture("https://example.invalid", path, query, 200, []byte(tc.response))
			var result *depots.Response
			var err error
			if tc.list {
				result, err = fixture.service.List("member", nil)
			} else {
				result, err = fixture.service.Get("synthetic")
			}
			if err != nil || result == nil || string(result.Body) != tc.response || fixture.calls != 1 || !fixture.body.closed {
				t.Fatalf("response changed: %v", err)
			}
			fixture.header["X-Synthetic"][0] = "changed"
			if !reflect.DeepEqual(result.Header.Values("X-Synthetic"), []string{"first", "second"}) {
				t.Fatal("headers alias transport storage")
			}
			result.Header.Set("Other", "changed")
			if fixture.header.Get("Other") != "" {
				t.Fatal("result headers mutate transport storage")
			}
		})
	}
}

type depotReadFailure struct{}

func (depotReadFailure) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

type depotTimeout struct{}

func (depotTimeout) Error() string { return "synthetic timeout" }
func (depotTimeout) Timeout() bool { return true }

func TestOADepotStatusAndErrors(t *testing.T) {
	for _, status := range []int{200, 201, 204, 206, 299, 300, 302, 304, 400, 500} {
		fixture := newDepotFixture("https://example.invalid", "/api/v1/depot/synthetic", nil, status, []byte("opaque response"))
		fixture.header.Set("Location", "https://provider.invalid/do-not-follow")
		result, err := fixture.service.Get("synthetic")
		if result == nil || result.StatusCode != status || string(result.Body) != "opaque response" || result.Header.Get("Location") != "https://provider.invalid/do-not-follow" || fixture.calls != 1 || !fixture.body.closed {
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
		fixture := newDepotFixture("https://example.invalid", "/api/v1/depot/synthetic", nil, status, nil)
		fixture.body.Reader = io.MultiReader(strings.NewReader("partial"), depotReadFailure{})
		result, err := fixture.service.Get("synthetic")
		if !errors.Is(err, io.ErrUnexpectedEOF) || result == nil || string(result.Body) != "partial" || result.StatusCode != status || fixture.calls != 1 || !fixture.body.closed {
			t.Fatal("partial read failure lost")
		}
	}
	fixture := newDepotFixture("https://example.invalid", "", nil, 200, nil)
	want := &depotTimeout{}
	fixture.service.Client.Client.Transport = depotTransport(func(*http.Request) (*http.Response, error) { fixture.calls++; return nil, want })
	result, err := fixture.service.Get("private-depot-id")
	var timeout interface{ Timeout() bool }
	if result != nil || !errors.Is(err, want) || !errors.As(err, &timeout) || !timeout.Timeout() || fixture.calls != 1 {
		t.Fatal("transport cause or timeout lost")
	}
	if err.Error() != "depots: OA request failed" {
		t.Fatal("transport error exposes request details")
	}
}

func TestOADepotValidation(t *testing.T) {
	fixture := newDepotFixture("https://example.invalid", "", nil, 200, nil)
	for _, id := range []string{"", ".", ".."} {
		if result, err := fixture.service.Get(id); err == nil || result != nil {
			t.Fatal("invalid ID accepted")
		}
	}
	if result, err := fixture.service.List("", nil); err == nil || result != nil {
		t.Fatal("missing member accepted")
	}
	fixture.service.Client.APIKey = ""
	if result, err := fixture.service.Get("synthetic"); err == nil || result != nil {
		t.Fatal("missing key accepted")
	}
	if result, err := fixture.service.List("member", nil); err == nil || result != nil {
		t.Fatal("missing list key accepted")
	}
	fixture.service.Client.APIKey = "synthetic key"
	fixture.service.Client.BaseURL = "https://example.invalid/\n"
	if result, err := fixture.service.Get("synthetic"); err == nil || result != nil || err.Error() != "depots: OA request failed" {
		t.Fatal("invalid URL failure changed")
	}
	if fixture.calls != 0 {
		t.Fatal("invalid input reached transport")
	}
}
