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

const customDataRouteID = "0123456789abcdef0123456789ABCDEF"

type routeCustomDataBody struct {
	io.Reader
	closed int
}

func (body *routeCustomDataBody) Close() error { body.closed++; return nil }

type routeCustomDataFixture struct {
	base, routeID, payload string
	calls, status          int
	body                   *routeCustomDataBody
	failure                error
}

// Every request stays in memory. There is no default transport or network fallback.
func (fixture *routeCustomDataFixture) RoundTrip(request *http.Request) (*http.Response, error) {
	fixture.calls++
	if request.Body != nil {
		defer request.Body.Close()
	}
	if fixture.calls != 1 || request.Method != http.MethodPut || request.URL.Scheme+"://"+request.URL.Host+request.URL.Path != fixture.base+"/api/v5.0/routes/"+fixture.routeID+"/custom-data" || request.URL.Fragment != "" ||
		!reflect.DeepEqual(request.URL.Query(), url.Values{"api_key": {"synthetic +&? key"}}) || request.Header.Get("Content-Type") != "application/json" || request.Header.Get("Accept") != "application/json" || request.Header.Get("Authorization") != "" || request.Body == nil {
		return nil, errors.New("unexpected synthetic route custom-data request")
	}
	data, err := io.ReadAll(request.Body)
	if err != nil || request.ContentLength != int64(len(data)) || string(data) != fixture.payload {
		return nil, errors.New("unexpected synthetic route custom-data body")
	}
	if fixture.failure != nil {
		return nil, fixture.failure
	}
	return &http.Response{StatusCode: fixture.status, Header: http.Header{"Location": {"https://example.invalid/never-follow"}}, Body: fixture.body, Request: request}, nil
}

func newRouteCustomDataFixture(base, payload, response string) (*routing.V5Service, *routeCustomDataFixture) {
	service := routing.NewV5Service("synthetic +&? key")
	if base == "" {
		base = routing.V5BaseURL
	} else {
		service = routing.NewV5ServiceWithOptions("synthetic +&? key", 17*time.Second, base)
	}
	fixture := &routeCustomDataFixture{base: base, routeID: customDataRouteID, payload: payload, status: 200, body: &routeCustomDataBody{Reader: strings.NewReader(response)}}
	service.Client.Client.Transport = fixture
	return service, fixture
}

func TestRouteCustomDataRequests(t *testing.T) {
	for _, base := range []string{"", "https://example.invalid/custom"} {
		for _, tc := range []struct {
			values  map[string]string
			payload string
		}{
			{map[string]string{}, `{}`},
			{map[string]string{"": "", "exact": "9007199254740993", "label": "雪 & < >", "zero": "0"}, `{"":"","exact":"9007199254740993","label":"雪 \u0026 \u003c \u003e","zero":"0"}`},
		} {
			service, fixture := newRouteCustomDataFixture(base, tc.payload, `{"result":"retained"}`)
			before := make(map[string]string, len(tc.values))
			for key, value := range tc.values {
				before[key] = value
			}
			client, timeout := service.Client.Client, service.Client.Client.Timeout
			redirects := 0
			client.CheckRedirect = func(*http.Request, []*http.Request) error { redirects++; return nil }
			result, err := service.UpdateRouteCustomData(customDataRouteID, tc.values)
			if err != nil || result == nil || *result.Values["result"] != "retained" || fixture.calls != 1 || fixture.body.closed != 1 {
				t.Fatalf("request failed: %v", err)
			}
			if !reflect.DeepEqual(tc.values, before) || service.Client.Client != client || client.Transport != fixture || client.Timeout != timeout || service.Client.BaseURL != base && base != "" || redirects != 0 {
				t.Fatal("input or configured client changed")
			}
			_ = client.CheckRedirect(nil, nil)
			if redirects != 1 {
				t.Fatal("caller redirect policy changed")
			}
		}
	}
}

func TestRouteCustomDataResponses(t *testing.T) {
	for _, status := range []int{200, 201, 202} {
		body := ` {"empty":"","null":null,"exact":"184467440737095516160","future":"雪"} `
		service, fixture := newRouteCustomDataFixture("", `{}`, body)
		fixture.status = status
		result, err := service.UpdateRouteCustomData(customDataRouteID, map[string]string{})
		if err != nil || result == nil || string(result.Raw) != body || *result.Values["empty"] != "" || result.Values["null"] != nil || *result.Values["exact"] != "184467440737095516160" || *result.Values["future"] != "雪" || fixture.body.closed != 1 {
			t.Fatal("dictionary representation changed")
		}
		result.Raw[2] = 'X'
		if *result.Values["exact"] != "184467440737095516160" {
			t.Fatal("decoded fields alias raw bytes")
		}
	}
	service, fixture := newRouteCustomDataFixture("", `{}`, `{}`)
	result, err := service.UpdateRouteCustomData(customDataRouteID, map[string]string{})
	if err != nil || result == nil || result.Values == nil || len(result.Values) != 0 || fixture.calls != 1 {
		t.Fatal("empty dictionary changed")
	}
	for _, body := range []string{"", `null`, `[]`, `true`, `"text"`, `{`, `{} {}`, `{"field":1}`, `{"field":false}`, `{"field":[]}`, `{"field":{}}`, "\u00a0{}"} {
		service, fixture := newRouteCustomDataFixture("", `{}`, body)
		result, err := service.UpdateRouteCustomData(customDataRouteID, map[string]string{})
		if err == nil || result != nil || fixture.calls != 1 || fixture.body.closed != 1 {
			t.Fatal("non-dictionary or non-string value accepted")
		}
	}
}

type routeCustomDataReadFailure struct{}

func (routeCustomDataReadFailure) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestRouteCustomDataErrors(t *testing.T) {
	for _, status := range []int{301, 302, 303, 307, 308, 400, 404, 500} {
		service, fixture := newRouteCustomDataFixture("", `{}`, `{"private":"synthetic response"}`)
		fixture.status = status
		result, err := service.UpdateRouteCustomData(customDataRouteID, map[string]string{})
		if result != nil || !errors.Is(err, route4me.InvalidStatusCode) || fixture.calls != 1 || fixture.body.closed != 1 || strings.Contains(err.Error(), "synthetic") || strings.Contains(err.Error(), "api_key") {
			t.Fatal("status handling, redirect refusal or safe error changed")
		}
	}
	for _, status := range []int{200, 500} {
		service, fixture := newRouteCustomDataFixture("", `{}`, `{"field":`)
		fixture.status = status
		fixture.body.Reader = io.MultiReader(fixture.body.Reader, routeCustomDataReadFailure{})
		result, err := service.UpdateRouteCustomData(customDataRouteID, map[string]string{})
		if result != nil || !errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, route4me.InvalidStatusCode) || fixture.body.closed != 1 {
			t.Fatal("read error precedence changed")
		}
	}
	service, fixture := newRouteCustomDataFixture("", `{}`, `{}`)
	fixture.failure = context.DeadlineExceeded
	result, err := service.UpdateRouteCustomData(customDataRouteID, map[string]string{})
	var timeout interface{ Timeout() bool }
	if result != nil || !errors.Is(err, context.DeadlineExceeded) || !errors.As(err, &timeout) || !timeout.Timeout() || fixture.calls != 1 || strings.Contains(err.Error(), "api_key") {
		t.Fatal("safe transport cause lost")
	}
	service, fixture = newRouteCustomDataFixture("", `{}`, `{"synthetic_private_field":42}`)
	result, err = service.UpdateRouteCustomData(customDataRouteID, map[string]string{})
	var decodeError *json.UnmarshalTypeError
	if result != nil || !errors.As(err, &decodeError) || strings.Contains(err.Error(), "synthetic_private_field") || fixture.body.closed != 1 {
		t.Fatal("safe decoding cause lost")
	}
	service, fixture = newRouteCustomDataFixture("", `{}`, `{}`)
	service.Client.BaseURL = ":synthetic-invalid"
	result, err = service.UpdateRouteCustomData(customDataRouteID, map[string]string{})
	if result != nil || err == nil || fixture.calls != 0 || strings.Contains(err.Error(), "synthetic") {
		t.Fatal("invalid base URL reached transport or leaked")
	}
}

func TestRouteCustomDataValidation(t *testing.T) {
	for _, id := range []string{"", ".", "..", strings.Repeat("a", 31), strings.Repeat("a", 33), strings.Repeat("g", 32), strings.Repeat("é", 16), customDataRouteID + "\n", customDataRouteID[:31] + "/"} {
		service, fixture := newRouteCustomDataFixture("", `{}`, `{}`)
		if result, err := service.UpdateRouteCustomData(id, map[string]string{}); err == nil || result != nil || fixture.calls != 0 {
			t.Fatal("invalid route ID reached transport")
		}
	}
	service, fixture := newRouteCustomDataFixture("", `{}`, `{}`)
	if result, err := service.UpdateRouteCustomData(customDataRouteID, nil); err == nil || result != nil || fixture.calls != 0 {
		t.Fatal("nil dictionary reached transport")
	}
}

func ExampleV5Service_UpdateRouteCustomData() {
	service, _ := newRouteCustomDataFixture("", `{"dispatch":"ready","optional":""}`, `{"dispatch":"ready","optional":""}`)
	result, err := service.UpdateRouteCustomData(customDataRouteID, map[string]string{"dispatch": "ready", "optional": ""})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(*result.Values["dispatch"])
	fmt.Println("Optional empty:", *result.Values["optional"] == "")
	// Output:
	// ready
	// Optional empty: true
}
