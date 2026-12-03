package telematics_test

import (
	"encoding/json"
	"errors"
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

func TestConnectionServiceConstructors(t *testing.T) {
	service := telematics.NewConnectionService("example-key")
	if service.Client.APIKey != "example-key" || service.Client.BaseURL != "https://api.route4me.com" || service.Client.Client.Timeout != route4me.DefaultTimeout {
		t.Fatal("default connection client settings were not retained")
	}
	service = telematics.NewConnectionServiceWithOptions("example-key", 17*time.Second, "https://example.invalid")
	if service.Client.BaseURL != "https://example.invalid" || service.Client.Client.Timeout != 17*time.Second {
		t.Fatal("custom connection client settings were not retained")
	}
}

func TestConnectionServiceForms(t *testing.T) {
	empty, account, providerKey, host, user, password, vendor := "", "fleet & east", "example-provider-key", "example.invalid", "example-user", "example-password", "example-vendor"
	zero, id, enabled := 0, int64(7), false
	parameters := &telematics.ConnectionParameters{
		Name: &empty, AccountID: &account, ProviderAPIKey: &providerKey, Host: &host,
		Username: &user, Password: &password, Vendor: &vendor, VendorID: &id, UserID: &id,
		VehiclePositionRefreshRate: &zero, IsEnabled: &enabled, ValidateRemoteCredentials: &enabled,
	}
	original := *parameters
	form := url.Values{
		"name": []string{""}, "account_id": []string{account}, "api_key": []string{providerKey},
		"host": []string{host}, "username": []string{user}, "password": []string{password},
		"vendor": []string{vendor}, "vendor_id": []string{"7"}, "user_id": []string{"7"},
		"vehicle_position_refresh_rate": []string{"0"}, "is_enabled": []string{"0"}, "validate_remote_credentials": []string{"0"},
	}
	for _, method := range []string{http.MethodPost, http.MethodPut} {
		for _, populated := range []bool{false, true} {
			t.Run(method+"/"+map[bool]string{false: "omitted", true: "explicit"}[populated], func(t *testing.T) {
				input, wantForm := &telematics.ConnectionParameters{}, url.Values{}
				if populated {
					input, wantForm = parameters, form
				}
				query := url.Values{"api_token": []string{"example-token+&"}}
				if method == http.MethodPut {
					query.Set("connection_token", "example-connection+&")
				}
				service, fixture := newConnectionFixture(method, "/api.v4/telematics/connections.php", query, wantForm, `{"id":"8","vendor_id":7,"is_enabled":0}`)
				var connection *telematics.Connection
				var err error
				if method == http.MethodPost {
					connection, err = service.Create("example-token+&", input)
				} else {
					connection, err = service.Update("example-token+&", "example-connection+&", input)
				}
				if err != nil {
					t.Fatal(err)
				}
				if fixture.calls != 1 || connection.ID != "8" || connection.VendorID != "7" || connection.IsEnabled == nil || bool(*connection.IsEnabled) {
					t.Fatal("connection response was not preserved")
				}
			})
		}
	}
	if !reflect.DeepEqual(*parameters, original) {
		t.Fatal("connection parameters were changed")
	}
}

func TestConnectionServiceRequiredInput(t *testing.T) {
	service, fixture := newConnectionFixture("", "", nil, nil, "")
	checks := []func() error{
		func() error { _, err := service.RegisterMember(0); return err },
		func() error { _, err := service.RegisterMember(-1); return err },
		func() error { _, err := service.List(""); return err },
		func() error { _, err := service.Get("", "example-connection"); return err },
		func() error { _, err := service.Get("example-token", ""); return err },
		func() error { _, err := service.Delete("example-token", ""); return err },
		func() error { _, err := service.Create("example-token", nil); return err },
		func() error {
			_, err := service.Update("example-token", "", &telematics.ConnectionParameters{})
			return err
		},
		func() error { _, err := service.Update("example-token", "example-connection", nil); return err },
	}
	for i, check := range checks {
		if err := check(); err == nil {
			t.Errorf("input case %d accepted missing required data", i)
		}
	}
	if fixture.calls != 0 {
		t.Fatalf("invalid input sent %d requests", fixture.calls)
	}
}

type connectionObservedBody struct {
	reader io.Reader
	closed bool
}

func (body *connectionObservedBody) Read(data []byte) (int, error) { return body.reader.Read(data) }
func (body *connectionObservedBody) Close() error                  { body.closed = true; return nil }

type connectionReadFailure struct{}

func (connectionReadFailure) Read(data []byte) (int, error) {
	return copy(data, "["), io.ErrUnexpectedEOF
}

func TestConnectionServiceErrorsAndBodyClosure(t *testing.T) {
	transportErr := errors.New("synthetic transport failure")
	for _, failure := range []string{"transport", "http", "JSON", "read", "http read", "success"} {
		t.Run(failure, func(t *testing.T) {
			service, fixture := newConnectionFixture(http.MethodGet, "/api.v4/telematics/connections.php",
				url.Values{"api_token": []string{"example-token"}}, nil, "")
			body := &connectionObservedBody{reader: strings.NewReader("[]")}
			fixture.responseBody = body
			switch failure {
			case "transport":
				fixture.transportErr = transportErr
			case "http":
				fixture.status = http.StatusTooManyRequests
				body.reader = strings.NewReader("synthetic unavailable response")
			case "JSON":
				body.reader = strings.NewReader("[")
			case "read", "http read":
				body.reader = connectionReadFailure{}
				if failure == "http read" {
					fixture.status = http.StatusServiceUnavailable
				}
			}
			httpClient := &http.Client{Transport: fixture, Timeout: 17 * time.Second}
			service.Client.Client = httpClient
			_, err := service.List("example-token")
			if fixture.calls != 1 || service.Client.Client != httpClient {
				t.Fatal("configured HTTP client was not used")
			}
			if failure != "transport" && !body.closed {
				t.Fatal("response body was not closed")
			}
			switch failure {
			case "transport":
				if !errors.Is(err, transportErr) {
					t.Fatalf("transport error = %v", err)
				}
				if strings.Contains(err.Error(), "example-token") || strings.Contains(err.Error(), "example-key") || strings.Contains(err.Error(), "api_token") {
					t.Fatal("request query was included in the error message")
				}
			case "http":
				var statusErr *telematics.HTTPError
				if !errors.Is(err, route4me.InvalidStatusCode) || !errors.As(err, &statusErr) || statusErr.StatusCode != http.StatusTooManyRequests || string(statusErr.Body) != "synthetic unavailable response" {
					t.Fatalf("HTTP error = %v", err)
				}
				if strings.Contains(err.Error(), "synthetic unavailable response") {
					t.Fatal("response body leaked into error message")
				}
			case "JSON":
				var syntaxErr *json.SyntaxError
				if !errors.As(err, &syntaxErr) {
					t.Fatalf("JSON error = %v", err)
				}
			case "read", "http read":
				if !errors.Is(err, io.ErrUnexpectedEOF) {
					t.Fatalf("read error = %v", err)
				}
			case "success":
				if err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

type connectionTimeout struct{}

func (connectionTimeout) Error() string   { return "synthetic timeout" }
func (connectionTimeout) Timeout() bool   { return true }
func (connectionTimeout) Temporary() bool { return true }

func TestConnectionServiceTimeout(t *testing.T) {
	service, fixture := newConnectionFixture(http.MethodGet, "/api.v4/telematics/connections.php",
		url.Values{"api_token": []string{"example-token"}}, nil, "")
	fixture.transportErr = connectionTimeout{}
	_, err := service.List("example-token")
	var timeout interface{ Timeout() bool }
	var temporary interface{ Temporary() bool }
	if !errors.Is(err, fixture.transportErr) || !errors.As(err, &timeout) || !timeout.Timeout() || !errors.As(err, &temporary) || !temporary.Temporary() {
		t.Fatalf("timeout behavior was lost: %v", err)
	}
	if strings.Contains(err.Error(), "example-token") || strings.Contains(err.Error(), "example-key") {
		t.Fatal("request query was included in the timeout message")
	}
}

func TestConnectionServiceEmptyListAndRegistration(t *testing.T) {
	for _, response := range []string{"[]", "null"} {
		service, _ := newConnectionFixture(http.MethodGet, "/api.v4/telematics/connections.php",
			url.Values{"api_token": []string{"example-token"}}, nil, response)
		connections, err := service.List("example-token")
		if err != nil || len(connections) != 0 {
			t.Fatalf("empty list: %v", err)
		}
	}
	service, _ := newConnectionFixture(http.MethodGet, "/api.v4/telematics/register.php",
		url.Values{"member_id": []string{"17"}}, nil, `{"api_token":"example-token","id":"17"}`)
	member, err := service.RegisterMember(17)
	if err != nil || member.ID != "17" || member.APIToken != "example-token" {
		t.Fatalf("registration error = %v", err)
	}
}
