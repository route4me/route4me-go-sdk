package telematics_test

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
	"github.com/route4me/route4me-go-sdk/telematics"
)

var gatewayVehicleOperations = []struct {
	name, suffix string
	call         func(*telematics.GatewayService, string) (*telematics.GatewayResponse, error)
}{
	{"vehicles", "/vehicles", (*telematics.GatewayService).GetVehicles},
	{"locations", "/vehicles/locations", (*telematics.GatewayService).GetVehicleLocations},
	{"resync", "/vehicles/resync", (*telematics.GatewayService).ResyncVehicles},
}

type gatewayVehicleBody struct {
	io.Reader
	closed bool
}

func (body *gatewayVehicleBody) Close() error { body.closed = true; return nil }

type gatewayVehicleFixture struct {
	scheme, host, path, token string
	accept                    string
	status                    int
	calls                     int
	body                      *gatewayVehicleBody
	header                    http.Header
	err                       error
}

// No request can leave this fixture, including redirects or unexpected calls.
func (fixture *gatewayVehicleFixture) RoundTrip(request *http.Request) (*http.Response, error) {
	fixture.calls++
	accept := fixture.accept
	if accept == "" {
		accept = "application/json"
	}
	if fixture.calls != 1 || request.Method != http.MethodGet || request.Body != nil || request.ContentLength != 0 ||
		request.URL.Scheme != fixture.scheme || request.URL.Host != fixture.host || request.URL.EscapedPath() != fixture.path ||
		request.URL.Fragment != "" || !reflect.DeepEqual(request.URL.Query(), url.Values{"api_token": {fixture.token}}) ||
		request.Header.Get("Accept") != accept || request.Header.Get("Authorization") != "" || request.Header.Get("Content-Type") != "" {
		return nil, errors.New("unexpected gateway vehicle request")
	}
	if fixture.err != nil {
		return nil, fixture.err
	}
	return &http.Response{StatusCode: fixture.status, Body: fixture.body, Header: fixture.header, Request: request}, nil
}

func newGatewayVehicleFixture(baseURL, path, response string, status int) (*telematics.GatewayService, *gatewayVehicleFixture) {
	const apiToken = "synthetic +&? API token"
	var service *telematics.GatewayService
	if baseURL == "" {
		service = telematics.NewGatewayService(apiToken)
		baseURL = telematics.GatewayBaseURL
	} else {
		service = telematics.NewGatewayServiceWithOptions(apiToken, 11*time.Second, baseURL)
	}
	expected, err := url.Parse(baseURL)
	if err != nil {
		panic(err)
	}
	fixture := &gatewayVehicleFixture{
		scheme: expected.Scheme, host: expected.Host, path: expected.EscapedPath() + path, token: apiToken, status: status,
		body: &gatewayVehicleBody{Reader: strings.NewReader(response)}, header: http.Header{"X-Synthetic": {"first", "second"}},
	}
	service.Client.Transport = fixture
	return service, fixture
}

func TestGatewayVehiclesRequests(t *testing.T) {
	for _, operation := range gatewayVehicleOperations {
		for _, baseURL := range []string{"", "https://example.invalid/custom"} {
			for _, tc := range []struct{ token, escaped string }{
				{"synthetic-connection", "synthetic-connection"},
				{"a/b ?#%+", "a%2Fb%20%3F%23%25+"},
				{"%2F", "%252F"},
			} {
				t.Run(operation.name+baseURL+tc.escaped, func(t *testing.T) {
					service, fixture := newGatewayVehicleFixture(baseURL, "/api/connections/"+tc.escaped+operation.suffix, `[]`, 200)
					client := service.Client
					redirectCalls := 0
					client.CheckRedirect = func(*http.Request, []*http.Request) error { redirectCalls++; return nil }
					redirectPolicy := reflect.ValueOf(client.CheckRedirect).Pointer()
					result, err := operation.call(service, tc.token)
					if err != nil || result == nil || result.StatusCode != 200 || string(result.Body) != `[]` || fixture.calls != 1 || !fixture.body.closed {
						t.Fatalf("request failed: %v", err)
					}
					wantTimeout := 11 * time.Second
					if baseURL == "" {
						wantTimeout = route4me.DefaultTimeout
					}
					if service.Client != client || client.Transport != fixture || client.Timeout != wantTimeout || reflect.ValueOf(client.CheckRedirect).Pointer() != redirectPolicy || redirectCalls != 0 {
						t.Fatal("configured client changed")
					}
				})
			}
		}
	}
}

func TestGatewayVehiclesResponses(t *testing.T) {
	responses := []string{
		`[{"vehicle_id":"synthetic-vehicle","vehicle_location":"provider-location","vehicle_weight":9007199254740993,"custom_data":{"future":null,"precision":0.1234567890123456789}}]`,
		`[{"vehicle_id":"synthetic-vehicle","EventDateTime":"provider-timestamp","Speed":0,"Latitude":0.1234567890123456789,"Longitude":-1,"custom_data":{"isDriving":false}},{"vehicle_id":"other","speed":1}]`,
		`{"status":"synthetic-acknowledgment","future":{"count":9007199254740993}}`,
	}
	for i, operation := range gatewayVehicleOperations {
		for _, response := range []string{responses[i], `[]`, `{}`, `null`, "", "\x00non-JSON\xff"} {
			service, fixture := newGatewayVehicleFixture("https://example.invalid", "/api/connections/synthetic"+operation.suffix, response, 200)
			result, err := operation.call(service, "synthetic")
			if err != nil || result == nil || string(result.Body) != response || fixture.calls != 1 || !fixture.body.closed {
				t.Fatalf("response changed: %v", err)
			}
			fixture.header["X-Synthetic"][0] = "changed"
			if !reflect.DeepEqual(result.Header.Values("X-Synthetic"), []string{"first", "second"}) {
				t.Fatal("response header shares transport storage")
			}
			result.Header.Set("Other", "changed")
			if fixture.header.Get("Other") != "" {
				t.Fatal("caller headers changed transport storage")
			}
		}
	}
}

type gatewayVehicleReadFailure struct{ cause error }

func (reader gatewayVehicleReadFailure) Read([]byte) (int, error) { return 0, reader.cause }

func TestGatewayVehiclesStatusAndErrors(t *testing.T) {
	for _, operation := range gatewayVehicleOperations {
		for _, status := range []int{200, 201, 202, 204, 299, 302, 307, 308, 400, 500} {
			service, fixture := newGatewayVehicleFixture("https://example.invalid", "/api/connections/synthetic"+operation.suffix, "opaque acknowledgment", status)
			fixture.header.Set("Location", "https://provider.invalid/do-not-follow")
			redirectCalls := 0
			service.Client.CheckRedirect = func(*http.Request, []*http.Request) error { redirectCalls++; return nil }
			result, err := operation.call(service, "synthetic")
			if result == nil || result.StatusCode != status || string(result.Body) != "opaque acknowledgment" || result.Header.Get("Location") != "https://provider.invalid/do-not-follow" || fixture.calls != 1 || !fixture.body.closed || redirectCalls != 0 {
				t.Fatal("status response lost or followed")
			}
			if status >= 200 && status < 300 {
				if err != nil {
					t.Fatal(err)
				}
			} else {
				var statusErr *telematics.HTTPError
				if !errors.Is(err, route4me.InvalidStatusCode) || !errors.As(err, &statusErr) || statusErr.StatusCode != status || string(statusErr.Body) != string(result.Body) {
					t.Fatal("HTTP error details lost")
				}
				if strings.Contains(err.Error(), "opaque acknowledgment") {
					t.Fatal("HTTP error logs body")
				}
			}
		}
		for _, status := range []int{200, 500} {
			service, fixture := newGatewayVehicleFixture("https://example.invalid", "/api/connections/synthetic"+operation.suffix, "partial", status)
			readErr := errors.New("synthetic-private-read-error")
			fixture.body.Reader = io.MultiReader(fixture.body.Reader, gatewayVehicleReadFailure{readErr})
			result, err := operation.call(service, "synthetic")
			if result == nil || result.StatusCode != status || string(result.Body) != "partial" || !errors.Is(err, readErr) || fixture.calls != 1 || !fixture.body.closed {
				t.Fatal("partial response lost")
			}
			if err.Error() != "telematics: HTTP request failed" {
				t.Fatal("read error logs details")
			}
		}
		service, fixture := newGatewayVehicleFixture("https://example.invalid", "/api/connections/synthetic"+operation.suffix, "", 200)
		fixture.err = context.DeadlineExceeded
		result, err := operation.call(service, "synthetic")
		var timeout interface{ Timeout() bool }
		if result != nil || !errors.Is(err, context.DeadlineExceeded) || !errors.As(err, &timeout) || !timeout.Timeout() || fixture.calls != 1 || err.Error() != "telematics: HTTP request failed" {
			t.Fatal("transport cause or timeout lost")
		}
	}
}

func TestGatewayVehiclesValidation(t *testing.T) {
	for _, operation := range gatewayVehicleOperations {
		service, fixture := newGatewayVehicleFixture("https://example.invalid", "", "", 200)
		for _, token := range []string{"", ".", ".."} {
			if result, err := operation.call(service, token); result != nil || err == nil || fixture.calls != 0 {
				t.Fatal("invalid token reached transport")
			}
		}
		service = telematics.NewGatewayService("")
		service.Client.Transport = fixture
		if result, err := operation.call(service, "synthetic"); result != nil || err == nil || fixture.calls != 0 {
			t.Fatal("missing API token reached transport")
		}
		service = telematics.NewGatewayServiceWithOptions("synthetic-api-token", time.Second, ":invalid-synthetic-private-url")
		service.Client.Transport = fixture
		if result, err := operation.call(service, "synthetic"); result != nil || err == nil || fixture.calls != 0 || err.Error() != "telematics: HTTP request failed" {
			t.Fatal("invalid URL was sent or logged")
		}
	}
}

func ExampleGatewayService_GetVehicles() {
	service, _ := newGatewayVehicleFixture("", "/api/connections/synthetic/vehicles", `[{"vehicle_id":"synthetic-vehicle","custom_data":{}}]`, 200)
	response, err := service.GetVehicles("synthetic")
	if err != nil {
		fmt.Println("vehicle read failed:", err)
		return
	}
	var vehicles []json.RawMessage
	if err := json.Unmarshal(response.Body, &vehicles); err != nil {
		fmt.Println("response decoding failed:", err)
		return
	}
	fmt.Println(response.StatusCode, len(vehicles))
	// Output: 200 1
}

func ExampleGatewayService_GetVehicleLocations() {
	service, _ := newGatewayVehicleFixture("", "/api/connections/synthetic/vehicles/locations", `[{"vehicle_id":"synthetic-vehicle","Latitude":0,"Longitude":0}]`, 200)
	response, err := service.GetVehicleLocations("synthetic")
	if err != nil {
		fmt.Println("location read failed:", err)
		return
	}
	var locations []json.RawMessage
	if err := json.Unmarshal(response.Body, &locations); err != nil {
		fmt.Println("response decoding failed:", err)
		return
	}
	fmt.Println(response.StatusCode, len(locations))
	// Output: 200 1
}

func ExampleGatewayService_ResyncVehicles() {
	// The transport is entirely in memory; no actual resynchronization is requested.
	service, _ := newGatewayVehicleFixture("", "/api/connections/synthetic/vehicles/resync", `{"status":"synthetic-acknowledgment"}`, 200)
	response, err := service.ResyncVehicles("synthetic")
	if err != nil {
		fmt.Println("resync request failed:", err)
		return
	}
	// HTTP success acknowledges the request; it does not establish completion.
	fmt.Println(response.StatusCode)
	// Output: 200
}
