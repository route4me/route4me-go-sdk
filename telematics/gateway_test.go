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

type gatewayFixture struct {
	host, token, response string
	status                int
	err                   error
	body                  io.ReadCloser
	calls                 int
}

// All fixture values are synthetic. This transport never delegates to a network.
func (fixture *gatewayFixture) RoundTrip(request *http.Request) (*http.Response, error) {
	fixture.calls++
	if request.Body != nil {
		defer request.Body.Close()
		body, err := io.ReadAll(request.Body)
		if err != nil || len(body) != 0 {
			return nil, errors.New("unexpected gateway request body")
		}
	}
	if fixture.calls != 1 || request.Method != http.MethodGet || request.URL.Scheme != "https" ||
		request.URL.Host != fixture.host || request.URL.EscapedPath() != "/api/connections" ||
		request.ContentLength != 0 || request.Header.Get("Content-Type") != "" || request.Header.Get("Authorization") != "" ||
		request.Header.Get("Accept") != "application/json" ||
		!reflect.DeepEqual(request.URL.Query(), url.Values{"api_token": {fixture.token}}) {
		return nil, errors.New("unexpected gateway request")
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

func newGatewayFixture(response string) (*telematics.GatewayService, *gatewayFixture) {
	const token = "synthetic +&? token"
	service := telematics.NewGatewayServiceWithOptions(token, 13*time.Second, "https://example.invalid")
	fixture := &gatewayFixture{host: "example.invalid", token: token, response: response, status: http.StatusOK}
	service.Client.Transport = fixture
	return service, fixture
}

func TestGatewayConnectionsRequest(t *testing.T) {
	service, fixture := newGatewayFixture(`[]`)
	client := service.Client
	result, err := service.List()
	if err != nil || result == nil || len(result) != 0 || fixture.calls != 1 {
		t.Fatalf("gateway listing failed: %v", err)
	}
	if service.Client != client || client.Transport != fixture || client.Timeout != 13*time.Second {
		t.Fatal("configured client, transport or timeout changed")
	}
	service = telematics.NewGatewayService("synthetic-token")
	if service.Client == nil || service.Client.Timeout != route4me.DefaultTimeout || service.Client == http.DefaultClient {
		t.Fatal("gateway constructor defaults changed")
	}
	// Replace the transport even for the default-host check before any call.
	fixture = &gatewayFixture{host: "production-api-telematics.route4me.com", token: "synthetic-token", response: `null`, status: http.StatusOK}
	service.Client.Transport = fixture
	if result, err := service.List(); err != nil || result != nil || fixture.calls != 1 {
		t.Fatalf("gateway default host or null response changed: %v", err)
	}
	service = telematics.NewGatewayService("")
	service.Client.Transport = fixture
	if result, err := service.List(); result != nil || err == nil || fixture.calls != 1 {
		t.Fatal("missing API token reached transport")
	}
}

type gatewayBody struct {
	io.Reader
	closed bool
}

func (body *gatewayBody) Close() error { body.closed = true; return nil }

type gatewayReadError struct{}

func (gatewayReadError) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestGatewayConnectionsResponse(t *testing.T) {
	service, fixture := newGatewayFixture(`[{"id":9007199254740993,"user_id":"9223372036854775807","name":"Primary","vendor":"synthetic-vendor","vendor_id":17,"host":"synthetic.invalid","api_key":"dummy-provider-key","account_id":"dummy-account","username":"dummy-user","password":"dummy-password","connection_token":"dummy-connection-token","is_enabled":1,"vehicle_position_refresh_rate":0,"max_idle_time":0,"synced_vehicles_count":0,"total_vehicles_count":9007199254740993,"total_addresses_count":0,"last_vehicles_reload":"2026-01-01 00:00:00","last_position_reload":1767225600,"last_addresses_reload":null,"created_at":"2026-01-01","updated_at":null,"metadata":{"exact":9007199254740993}},{"id":"18","name":"Secondary","is_enabled":false,"host":null,"api_key":null,"password":null},{"id":19,"is_enabled":null}]`)
	body := &gatewayBody{Reader: strings.NewReader(fixture.response)}
	fixture.body = body
	result, err := service.List()
	if err != nil || len(result) != 3 || fixture.calls != 1 || !body.closed {
		t.Fatalf("gateway response failed: %v", err)
	}
	first, second := result[0], result[1]
	if first.ID != "9007199254740993" || first.UserID != "9223372036854775807" || first.Name != "Primary" || first.Vendor != "synthetic-vendor" || first.VendorID != "17" || first.IsEnabled == nil || !bool(*first.IsEnabled) || first.Token != "dummy-connection-token" {
		t.Fatal("gateway identifiers, fields or boolean changed")
	}
	for _, item := range []struct {
		value *string
		want  string
	}{
		{first.Host, "synthetic.invalid"}, {first.ProviderAPIKey, "dummy-provider-key"}, {first.AccountID, "dummy-account"}, {first.Username, "dummy-user"}, {first.Password, "dummy-password"}, {first.CreatedAt, "2026-01-01"},
	} {
		if item.value == nil || *item.value != item.want {
			t.Fatal("gateway optional string changed")
		}
	}
	for _, count := range []*int64{first.VehiclePositionRefreshRate, first.MaxIdleTime, first.SyncedVehiclesCount, first.TotalAddressesCount} {
		if count == nil || *count != 0 {
			t.Fatal("gateway explicit zero changed")
		}
	}
	if first.TotalVehiclesCount == nil || *first.TotalVehiclesCount != 9007199254740993 || string(first.LastVehiclesReload) != `"2026-01-01 00:00:00"` || string(first.LastPositionReload) != "1767225600" || string(first.LastAddressesReload) != "null" || string(first.Metadata) != `{"exact":9007199254740993}` || first.UpdatedAt != nil {
		t.Fatal("gateway counts, raw timestamps or metadata changed")
	}
	if second.ID != "18" || second.Name != "Secondary" || second.IsEnabled == nil || bool(*second.IsEnabled) || second.Host != nil || second.ProviderAPIKey != nil || second.Password != nil || result[2].ID != "19" || result[2].IsEnabled != nil {
		t.Fatal("gateway order or optional values changed")
	}
}

type gatewayTimeoutError struct{}

func (gatewayTimeoutError) Error() string   { return "synthetic timeout" }
func (gatewayTimeoutError) Timeout() bool   { return true }
func (gatewayTimeoutError) Temporary() bool { return true }

func TestGatewayConnectionsErrors(t *testing.T) {
	failure := gatewayTimeoutError{}
	for _, tc := range []struct {
		name, response string
		status         int
		readError      bool
	}{
		{"transport", "", 0, false},
		{"created", `[]`, 201, false},
		{"no content", "", 204, false},
		{"rejected", `{"error":"dummy-sensitive-response"}`, 403, false},
		{"unavailable", "dummy-sensitive-response", 503, false},
		{"syntax", `[`, 200, false},
		{"trailing JSON", `[] []`, 200, false},
		{"wrong envelope", `{"data":[]}`, 200, false},
		{"partial records", `[{"id":1},{"vendor_id":false}]`, 200, false},
		{"read", "partial", 200, true},
		{"error body read", "partial", 503, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service, fixture := newGatewayFixture(tc.response)
			fixture.status = tc.status
			body := &gatewayBody{Reader: strings.NewReader(tc.response)}
			fixture.body = body
			if tc.name == "transport" {
				fixture.err = failure
			}
			if tc.readError {
				body.Reader = io.MultiReader(body.Reader, gatewayReadError{})
			}
			result, err := service.List()
			if result != nil || err == nil || fixture.calls != 1 {
				t.Fatal("expected one failed gateway request")
			}
			if tc.name != "transport" && !body.closed {
				t.Fatal("gateway response body was not closed")
			}
			switch {
			case tc.name == "transport":
				var timeout interface {
					Timeout() bool
					Temporary() bool
				}
				if !errors.Is(err, failure) || !errors.As(err, &timeout) || !timeout.Timeout() || !timeout.Temporary() || strings.Contains(err.Error(), "synthetic +&? token") || strings.Contains(err.Error(), "api_token") || strings.Contains(err.Error(), "example.invalid") {
					t.Fatal("gateway transport error behavior changed")
				}
			case tc.readError:
				if !errors.Is(err, io.ErrUnexpectedEOF) {
					t.Fatal("gateway body read error changed")
				}
			case tc.status != http.StatusOK:
				var statusError *telematics.HTTPError
				if !errors.As(err, &statusError) || !errors.Is(err, route4me.InvalidStatusCode) || statusError.StatusCode != tc.status || string(statusError.Body) != tc.response || strings.Contains(err.Error(), "dummy-sensitive-response") {
					t.Fatal("gateway status or body handling changed")
				}
			case tc.name == "syntax" || tc.name == "trailing JSON":
				var syntaxError *json.SyntaxError
				if !errors.As(err, &syntaxError) {
					t.Fatal("gateway JSON syntax error changed")
				}
			}
		})
	}
}

func ExampleGatewayService_List() {
	// This strict synthetic transport makes no provider or authentication calls.
	// Use NewGatewayService(existingAPIToken) for a configured gateway account.
	service, _ := newGatewayFixture(`[{"id":17,"name":"Example fleet","vendor":"synthetic-vendor"}]`)
	connections, err := service.List()
	if err != nil {
		fmt.Println("Connection listing failed:", err)
		return
	}
	for _, connection := range connections {
		fmt.Println(connection.ID, connection.Name, connection.Vendor)
	}
	// Output: 17 Example fleet synthetic-vendor
}
