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

type routeCustomDataReadFixture struct {
	*routeCustomDataFixture
	method, path string
}

func (fixture *routeCustomDataReadFixture) RoundTrip(request *http.Request) (*http.Response, error) {
	fixture.calls++
	if fixture.calls != 1 || request.Method != fixture.method || request.URL.Scheme+"://"+request.URL.Host+request.URL.Path != fixture.base+fixture.path || request.URL.Fragment != "" ||
		!reflect.DeepEqual(request.URL.Query(), url.Values{"api_key": {"synthetic +&? key"}}) || request.Header.Get("Accept") != "application/json" || request.Header.Get("Authorization") != "" {
		return nil, errors.New("unexpected synthetic custom-data read")
	}
	if fixture.method == http.MethodGet {
		if request.Body != nil || request.ContentLength != 0 || request.Header.Get("Content-Type") != "" {
			return nil, errors.New("custom-data GET has a body")
		}
	} else {
		if request.Body == nil || request.Header.Get("Content-Type") != "application/json" {
			return nil, errors.New("bulk read lacks JSON")
		}
		defer request.Body.Close()
		body, err := io.ReadAll(request.Body)
		if err != nil || request.ContentLength != int64(len(body)) || string(body) != fixture.payload {
			return nil, errors.New("bulk read payload changed")
		}
	}
	if fixture.failure != nil {
		return nil, fixture.failure
	}
	return &http.Response{StatusCode: fixture.status, Header: http.Header{"Location": {"https://elsewhere.invalid/never-follow"}}, Body: fixture.body, Request: request}, nil
}

type customDataReadCase struct {
	name, method, path, payload, response string
	call                                  func(*routing.V5Service) (json.RawMessage, error)
}

func customDataReadCases() []customDataReadCase {
	return []customDataReadCase{
		{"single", http.MethodGet, "/api/v5.0/routes/" + customDataRouteID + "/custom-data", "", `{"field":"value"}`, func(s *routing.V5Service) (json.RawMessage, error) {
			r, e := s.GetRouteCustomData(customDataRouteID)
			if e != nil {
				return nil, e
			}
			return r.Raw, nil
		}},
		{"bulk", http.MethodPost, "/api/v5.0/routes/custom-data/bulk", `{"route_ids":["` + customDataRouteID + `"]}`, `{"data":{}}`, func(s *routing.V5Service) (json.RawMessage, error) {
			r, e := s.GetBulkRouteCustomData([]string{customDataRouteID})
			if e != nil {
				return nil, e
			}
			return r.Raw, nil
		}},
		{"keys", http.MethodGet, "/api/v5.0/routes/custom-data/keys", "", `["field"]`, func(s *routing.V5Service) (json.RawMessage, error) {
			r, e := s.GetRouteCustomDataKeys()
			if e != nil {
				return nil, e
			}
			return r.Raw, nil
		}},
	}
}

func newCustomDataReadFixture(base string, tc customDataReadCase, body string) (*routing.V5Service, *routeCustomDataReadFixture) {
	service, inner := newRouteCustomDataFixture(base, tc.payload, body)
	fixture := &routeCustomDataReadFixture{routeCustomDataFixture: inner, method: tc.method, path: tc.path}
	service.Client.Client.Transport = fixture
	return service, fixture
}

func TestRouteCustomDataReadsRequests(t *testing.T) {
	for _, tc := range customDataReadCases() {
		for _, base := range []string{"", "https://custom-data.invalid/prefix"} {
			service, fixture := newCustomDataReadFixture(base, tc, tc.response)
			client := service.Client.Client
			policy := errors.New("original policy")
			redirects := 0
			client.CheckRedirect = func(*http.Request, []*http.Request) error { redirects++; return policy }
			raw, err := tc.call(service)
			if err != nil || string(raw) != tc.response || fixture.calls != 1 || fixture.body.closed != 1 || redirects != 0 || client.CheckRedirect(nil, nil) != policy || redirects != 1 {
				t.Fatal("request, response or redirect policy changed", err)
			}
			timeout := route4me.DefaultTimeout
			if base != "" {
				timeout = 17 * time.Second
			}
			if service.Client.Client != client || client.Transport != fixture || client.Timeout != timeout || service.Client.BaseURL != fixture.base {
				t.Fatal("configured client changed")
			}
		}
	}
	ids := []string{customDataRouteID, "", " route+&/雪 ", customDataRouteID}
	before := append([]string(nil), ids...)
	tc := customDataReadCases()[1]
	tc.payload = `{"route_ids":["` + customDataRouteID + `",""," route+\u0026/雪 ","` + customDataRouteID + `"]}`
	service, fixture := newCustomDataReadFixture("", tc, `{"data":[]}`)
	if _, err := service.GetBulkRouteCustomData(ids); err != nil || fixture.calls != 1 || !reflect.DeepEqual(ids, before) {
		t.Fatal("bulk string contents/order/duplicates changed", err)
	}
}

func TestRouteCustomDataReadsResponses(t *testing.T) {
	for _, status := range []int{200, 201, 202} {
		for _, tc := range customDataReadCases() {
			service, fixture := newCustomDataReadFixture("", tc, tc.response)
			fixture.status = status
			if raw, err := tc.call(service); err != nil || string(raw) != tc.response || fixture.body.closed != 1 {
				t.Fatal("successful status rejected", err)
			}
		}
	}
	body := ` {"":"","null":null,"exact":"9007199254740993","unicode":"雪"} `
	service, _ := newCustomDataReadFixture("", customDataReadCases()[0], body)
	single, err := service.GetRouteCustomData(customDataRouteID)
	if err != nil || string(single.Raw) != body || *single.Values[""] != "" || single.Values["null"] != nil || *single.Values["exact"] != "9007199254740993" || *single.Values["unicode"] != "雪" {
		t.Fatal("single dictionary fields lost")
	}
	for _, data := range []string{`{}`, `[]`, `null`, `{"route-a":{"empty":"","null":null},"route-b":null}`, `[{"route-a":{"field":"first"}},{"route-b":null},{"route-a":{"field":"last"}}]`} {
		body = ` {"data":` + data + `,"metadata":{"exact":9007199254740993}} `
		service, _ = newCustomDataReadFixture("", customDataReadCases()[1], body)
		bulk, err := service.GetBulkRouteCustomData([]string{customDataRouteID})
		if err != nil || string(bulk.Raw) != body || string(bulk.Data) != data {
			t.Fatal("bulk object/array structure, duplicates or metadata lost", err)
		}
	}
	service, _ = newCustomDataReadFixture("", customDataReadCases()[1], `{}`)
	bulk, err := service.GetBulkRouteCustomData([]string{customDataRouteID})
	if err != nil || bulk.Data != nil {
		t.Fatal("absent data changed")
	}
	body = `["last","",null,"last","9007199254740993","雪"]`
	service, _ = newCustomDataReadFixture("", customDataReadCases()[2], body)
	keys, err := service.GetRouteCustomDataKeys()
	if err != nil || string(keys.Raw) != body || len(keys.Keys) != 6 || *keys.Keys[0] != "last" || *keys.Keys[1] != "" || keys.Keys[2] != nil || *keys.Keys[3] != "last" || *keys.Keys[4] != "9007199254740993" {
		t.Fatal("key order/duplicates/null/strings changed")
	}
	service, _ = newCustomDataReadFixture("", customDataReadCases()[2], `[]`)
	keys, err = service.GetRouteCustomDataKeys()
	if err != nil || keys.Keys == nil || len(keys.Keys) != 0 {
		t.Fatal("empty keys array changed")
	}
	for _, tc := range customDataReadCases() {
		invalid := []string{"", `null`, `true`, `"text"`, `{`, `{} {}`}
		switch tc.name {
		case "single":
			invalid = append(invalid, `[]`, `{"field":1}`, `{"field":false}`, `{"field":{}}`)
		case "bulk":
			invalid = append(invalid, `[]`, `{"data":1}`, `{"data":true}`, `{"data":"text"}`)
		case "keys":
			invalid = append(invalid, `{}`, `[1]`, `[false]`, `[{}]`, `[[]]`)
		}
		for _, body := range invalid {
			service, fixture := newCustomDataReadFixture("", tc, body)
			if raw, err := tc.call(service); err == nil || raw != nil || fixture.body.closed != 1 {
				t.Fatal("invalid response accepted", tc.name)
			}
		}
	}
}

func TestRouteCustomDataReadsErrors(t *testing.T) {
	for _, tc := range customDataReadCases() {
		for _, status := range []int{301, 302, 303, 307, 308, 400, 404, 500} {
			service, fixture := newCustomDataReadFixture("", tc, `{"private":"synthetic"}`)
			fixture.status = status
			raw, err := tc.call(service)
			if raw != nil || !errors.Is(err, route4me.InvalidStatusCode) || fixture.calls != 1 || fixture.body.closed != 1 || strings.Contains(err.Error(), "synthetic") || strings.Contains(err.Error(), "api_key") {
				t.Fatal("HTTP error/closure/redirect refusal changed")
			}
		}
		for _, status := range []int{200, 500} {
			service, fixture := newCustomDataReadFixture("", tc, "partial")
			fixture.status = status
			fixture.body.Reader = io.MultiReader(fixture.body.Reader, routeCustomDataReadFailure{})
			if raw, err := tc.call(service); raw != nil || !errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, route4me.InvalidStatusCode) || fixture.body.closed != 1 {
				t.Fatal("read error precedence changed")
			}
		}
		service, fixture := newCustomDataReadFixture("", tc, tc.response)
		fixture.failure = context.DeadlineExceeded
		raw, err := tc.call(service)
		var timeout interface{ Timeout() bool }
		if raw != nil || !errors.Is(err, context.DeadlineExceeded) || !errors.As(err, &timeout) || !timeout.Timeout() || fixture.calls != 1 || strings.Contains(err.Error(), "api_key") {
			t.Fatal("transport cause lost or exposed")
		}
		service, fixture = newCustomDataReadFixture("", tc, tc.response)
		service.Client.BaseURL = ":synthetic-invalid"
		if raw, err := tc.call(service); raw != nil || err == nil || fixture.calls != 0 || strings.Contains(err.Error(), "synthetic") {
			t.Fatal("invalid URL reached transport or leaked")
		}
	}
}

func TestRouteCustomDataReadsValidationAndOwnership(t *testing.T) {
	for _, id := range []string{"", ".", "..", strings.Repeat("a", 31), strings.Repeat("a", 33), strings.Repeat("g", 32), strings.Repeat("é", 16), customDataRouteID[:31] + "/"} {
		service, fixture := newCustomDataReadFixture("", customDataReadCases()[0], `{}`)
		if result, err := service.GetRouteCustomData(id); err == nil || result != nil || fixture.calls != 0 {
			t.Fatal("invalid single-route ID reached transport")
		}
	}
	for _, ids := range [][]string{nil, {}} {
		service, fixture := newCustomDataReadFixture("", customDataReadCases()[1], `{}`)
		if result, err := service.GetBulkRouteCustomData(ids); err == nil || result != nil || fixture.calls != 0 {
			t.Fatal("empty bulk input reached transport")
		}
	}
	ids := []string{customDataRouteID}
	service, fixture := newCustomDataReadFixture("", customDataReadCases()[1], `{"data":{}}`)
	service.Client.Client.Transport = calendarTransport(func(request *http.Request) (*http.Response, error) {
		ids[0] = "changed after serialization"
		return fixture.RoundTrip(request)
	})
	if _, err := service.GetBulkRouteCustomData(ids); err != nil || fixture.calls != 1 {
		t.Fatal("body aliases caller slice", err)
	}
}

func ExampleV5Service_GetRouteCustomData() {
	service, _ := newCustomDataReadFixture("", customDataReadCases()[0], `{"dispatch":"ready","optional":""}`)
	result, err := service.GetRouteCustomData(customDataRouteID)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(*result.Values["dispatch"])
	// Output: ready
}

func ExampleV5Service_GetBulkRouteCustomData() {
	service, _ := newCustomDataReadFixture("", customDataReadCases()[1], `{"data":[{"route-a":{"dispatch":"ready"}}]}`)
	result, err := service.GetBulkRouteCustomData([]string{customDataRouteID})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(string(result.Data))
	// Output: [{"route-a":{"dispatch":"ready"}}]
}

func ExampleV5Service_GetRouteCustomDataKeys() {
	service, _ := newCustomDataReadFixture("", customDataReadCases()[2], `["dispatch","priority"]`)
	result, err := service.GetRouteCustomDataKeys()
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(*result.Keys[0], *result.Keys[1])
	// Output: dispatch priority
}
