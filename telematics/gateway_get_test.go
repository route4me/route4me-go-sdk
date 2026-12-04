package telematics_test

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
	"github.com/route4me/route4me-go-sdk/telematics"
)

type gatewayGetFixture struct {
	host, path, apiToken, response string
	status                         int
	err                            error
	body                           io.ReadCloser
	calls                          int
}

// This transport handles only the expected synthetic request, with no fallback.
func (fixture *gatewayGetFixture) RoundTrip(request *http.Request) (*http.Response, error) {
	fixture.calls++
	if request.Body != nil || request.ContentLength != 0 || fixture.calls != 1 ||
		request.Method != http.MethodGet || request.URL.Scheme != "https" ||
		request.URL.Host != fixture.host || request.URL.EscapedPath() != fixture.path ||
		request.URL.Fragment != "" || request.Header.Get("Accept") != "application/json" ||
		request.Header.Get("Authorization") != "" || request.Header.Get("Content-Type") != "" ||
		!reflect.DeepEqual(request.URL.Query(), url.Values{"api_token": {fixture.apiToken}}) {
		return nil, errors.New("unexpected gateway lookup request")
	}
	if fixture.err != nil {
		return nil, fixture.err
	}
	body := fixture.body
	if body == nil {
		body = io.NopCloser(strings.NewReader(fixture.response))
	}
	return &http.Response{StatusCode: fixture.status, Body: body, Request: request}, nil
}

func newGatewayGetFixture(token, response string) (*telematics.GatewayService, *gatewayGetFixture) {
	const apiToken = "synthetic +&? API token"
	service := telematics.NewGatewayServiceWithOptions(apiToken, 13*time.Second, "https://example.invalid/prefix")
	fixture := &gatewayGetFixture{
		host: "example.invalid", path: "/prefix/api/connections/" + url.PathEscape(token),
		apiToken: apiToken, response: response, status: http.StatusOK,
	}
	service.Client.Transport = fixture
	return service, fixture
}

func TestGatewayConnectionsGetRequest(t *testing.T) {
	for _, token := range []string{"synthetic-token", "synthetic /?&#%+ token", "%2F", "../synthetic"} {
		t.Run(token, func(t *testing.T) {
			service, fixture := newGatewayGetFixture(token, `{"name":"Synthetic fleet"}`)
			client := service.Client
			redirectCalled := false
			client.CheckRedirect = func(*http.Request, []*http.Request) error {
				redirectCalled = true
				return http.ErrUseLastResponse
			}
			result, err := service.GetByToken(token)
			if err != nil || result == nil || result.Name != "Synthetic fleet" || fixture.calls != 1 {
				t.Fatalf("lookup failed: %v", err)
			}
			if service.Client != client || client.Transport != fixture || client.Timeout != 13*time.Second || client.CheckRedirect == nil || redirectCalled {
				t.Fatal("configured HTTP client changed")
			}
		})
	}
	service := telematics.NewGatewayService("synthetic-api-token")
	fixture := &gatewayGetFixture{host: "production-api-telematics.route4me.com", path: "/api/connections/synthetic-token", apiToken: "synthetic-api-token", response: `null`, status: http.StatusOK}
	service.Client.Transport = fixture
	if result, err := service.GetByToken("synthetic-token"); err != nil || result != nil || fixture.calls != 1 {
		t.Fatalf("default host or null response changed: %v", err)
	}
	for _, token := range []string{"", ".", ".."} {
		service, fixture := newGatewayGetFixture(token, `{}`)
		if result, err := service.GetByToken(token); err == nil || result != nil || fixture.calls != 0 {
			t.Fatal("invalid connection token reached transport")
		}
	}
	service = telematics.NewGatewayService("")
	service.Client.Transport = fixture
	if result, err := service.GetByToken("synthetic-token"); err == nil || result != nil || fixture.calls != 1 {
		t.Fatal("missing API token reached transport")
	}
}

func TestGatewayConnectionsGetResponse(t *testing.T) {
	service, fixture := newGatewayGetFixture("synthetic-token", `{"id":9007199254740993,"user_id":"9223372036854775807","vendor_id":17,"name":"Synthetic fleet","vendor":"synthetic-vendor","connection_token":"synthetic-token","api_key":"synthetic-provider-key","password":null,"is_enabled":0,"vehicle_position_refresh_rate":0,"total_vehicles_count":9007199254740993,"last_vehicles_reload":1767225600,"last_position_reload":"2026-01-01","metadata":{"exact":9007199254740993}}`)
	body := &gatewayBody{Reader: strings.NewReader(fixture.response)}
	fixture.body = body
	result, err := service.GetByToken("synthetic-token")
	if err != nil || result == nil || fixture.calls != 1 || !body.closed {
		t.Fatalf("lookup decoding failed: %v", err)
	}
	if result.ID != "9007199254740993" || result.UserID != "9223372036854775807" || result.VendorID != "17" || result.Name != "Synthetic fleet" || result.Vendor != "synthetic-vendor" || result.Token != "synthetic-token" || result.ProviderAPIKey == nil || *result.ProviderAPIKey != "synthetic-provider-key" || result.Password != nil {
		t.Fatal("connection fields or exact IDs changed")
	}
	if result.IsEnabled == nil || bool(*result.IsEnabled) || result.VehiclePositionRefreshRate == nil || *result.VehiclePositionRefreshRate != 0 || result.TotalVehiclesCount == nil || *result.TotalVehiclesCount != 9007199254740993 || string(result.LastVehiclesReload) != "1767225600" || string(result.LastPositionReload) != `"2026-01-01"` || string(result.Metadata) != `{"exact":9007199254740993}` {
		t.Fatal("nullable values, counts or raw fields changed")
	}
}

type gatewayGetReadError struct{ err error }

func (reader gatewayGetReadError) Read([]byte) (int, error) { return 0, reader.err }

func TestGatewayConnectionsGetErrors(t *testing.T) {
	const sensitive = "synthetic-sensitive-detail"
	readFailure := errors.New(sensitive)
	for _, tc := range []struct {
		name, response string
		status         int
		failure        error
		readError      bool
	}{
		{"transport", "", 0, errors.New(sensitive), false},
		{"timeout", "", 0, gatewayTimeoutError{}, false},
		{"created", `{}`, 201, nil, false},
		{"no content", "", 204, nil, false},
		{"rejected", sensitive, 403, nil, false},
		{"syntax", `{`, 200, nil, false},
		{"trailing JSON", `{} {}`, 200, nil, false},
		{"array", `[]`, 200, nil, false},
		{"invalid number", `{"id":"` + sensitive + `"}`, 200, nil, false},
		{"partial", `{"name":"partial","vendor_id":false}`, 200, nil, false},
		{"read", `{}`, 200, nil, true},
		{"error body read", sensitive, 503, nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service, fixture := newGatewayGetFixture(sensitive, tc.response)
			fixture.status, fixture.err = tc.status, tc.failure
			body := &gatewayBody{Reader: strings.NewReader(tc.response)}
			fixture.body = body
			if tc.readError {
				body.Reader = io.MultiReader(body.Reader, gatewayGetReadError{readFailure})
			}
			result, err := service.GetByToken(sensitive)
			if err == nil || result != nil || fixture.calls != 1 || (tc.failure == nil && !body.closed) {
				t.Fatal("expected one failed lookup and closed response")
			}
			for _, secret := range []string{sensitive, fixture.apiToken, "api_token", fixture.host} {
				if strings.Contains(err.Error(), secret) {
					t.Fatal("lookup error message exposed request or response details")
				}
			}
			switch {
			case tc.failure != nil:
				if !errors.Is(err, tc.failure) {
					t.Fatal("underlying transport error lost")
				}
				if tc.name == "timeout" {
					var timeout interface{ Timeout() bool }
					if !errors.As(err, &timeout) || !timeout.Timeout() {
						t.Fatal("timeout information lost")
					}
				}
			case tc.readError:
				if !errors.Is(err, readFailure) {
					t.Fatal("underlying body read error lost")
				}
			case tc.status != http.StatusOK:
				var statusError *telematics.HTTPError
				if !errors.As(err, &statusError) || !errors.Is(err, route4me.InvalidStatusCode) || statusError.StatusCode != tc.status || string(statusError.Body) != tc.response {
					t.Fatal("HTTP status or response body lost")
				}
			case tc.name == "syntax" || tc.name == "trailing JSON":
				var syntaxError *json.SyntaxError
				if !errors.As(err, &syntaxError) {
					t.Fatal("underlying JSON error lost")
				}
			}
		})
	}
	service := telematics.NewGatewayServiceWithOptions("synthetic-api-token", time.Second, "https://%synthetic-sensitive-detail")
	fixture := &gatewayGetFixture{}
	service.Client.Transport = fixture
	_, err := service.GetByToken(sensitive)
	var urlError *url.Error
	if err == nil || !errors.As(err, &urlError) || strings.Contains(err.Error(), sensitive) || fixture.calls != 0 {
		t.Fatal("request construction error was not safely preserved")
	}
}

func ExampleGatewayService_GetByToken() {
	// Replace this strict offline fixture with NewGatewayService(existingAPIToken)
	// when using a configured gateway account. Do not log returned credentials.
	service, _ := newGatewayGetFixture("synthetic-token", `{"id":17,"name":"Example fleet","vendor":"synthetic-vendor"}`)
	connection, err := service.GetByToken("synthetic-token")
	if err != nil {
		fmt.Println("Connection lookup failed:", err)
		return
	}
	fmt.Println(connection.ID, connection.Name, connection.Vendor)
	// Output: 17 Example fleet synthetic-vendor
}
