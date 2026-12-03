package vendors

import (
	"errors"
	"io/ioutil"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/route4me/route4me-go-sdk"
)

type vendorTransport func(*http.Request) (*http.Response, error)

func (transport vendorTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	return transport(request)
}

func vendorResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Body:       ioutil.NopCloser(strings.NewReader(body)),
	}
}

func TestServiceConstructors(t *testing.T) {
	service := NewService("example-key")
	if service.Client == nil || service.Client.Client == nil {
		t.Fatal("default client was not initialized")
	}
	if service.Client.BaseURL != BaseURL || service.Client.APIKey != "example-key" ||
		service.Client.Client.Timeout != route4me.DefaultTimeout {
		t.Fatal("default client settings were not preserved")
	}

	service = NewServiceWithOptions("custom-key", 7*time.Second, "https://example.invalid")
	if service.Client.BaseURL != "https://example.invalid" || service.Client.APIKey != "custom-key" ||
		service.Client.Client.Timeout != 7*time.Second {
		t.Fatal("custom client settings were not preserved")
	}
}

func TestGetAllRequestAndDecoding(t *testing.T) {
	requests := 0
	service := NewServiceWithOptions("example-key", time.Second, "https://example.invalid")
	service.Client.Client.Transport = vendorTransport(func(request *http.Request) (*http.Response, error) {
		requests++
		if request.Method != http.MethodGet || request.URL.Host != "example.invalid" || request.URL.Path != "/api/v1/vendors" {
			t.Errorf("unexpected request: %s %s", request.Method, request.URL)
		}
		want := url.Values{"api_key": {"example-key"}, "format": {"json"}}
		if got := request.URL.Query(); !reflect.DeepEqual(got, want) {
			t.Errorf("query = %v, want %v", got, want)
		}
		if request.Body != nil && request.Body != http.NoBody {
			t.Error("GET request unexpectedly has a body")
		}
		return vendorResponse(http.StatusOK, `{"data":[{
			"id":17,"name":"north-fleet","title":"North Fleet","created_at":"2026-01-01 00:00:00","updated_at":"2026-01-02 00:00:00",
			"is_readonly":1,"is_integrated":true,"is_enabled":1,"icon":null,"hint":null,
			"credentials":[{"name":"account_id","is_required":true,"default":null}]
		},{
			"id":23,"name":"South Fleet","slug":"south-fleet","is_integrated":false,
			"website_url":"https://example.invalid/south","icon_url":"","logo_url":"https://example.invalid/logo.png","size":"regional"
		}]}`), nil
	})

	items, err := service.GetAll()
	if err != nil || len(items) != 2 || requests != 1 {
		t.Fatalf("GetAll returned %v, %v after %d requests", items, err, requests)
	}
	first := items[0]
	if first.ID != 17 || first.Name != "north-fleet" || first.Title != "North Fleet" ||
		first.CreatedAt != "2026-01-01 00:00:00" || first.UpdatedAt != "2026-01-02 00:00:00" ||
		!first.IsReadOnly || !first.IsIntegrated || !first.IsEnabled ||
		string(first.Icon) != "null" || string(first.Hint) != "null" {
		t.Fatalf("unexpected integrated vendor: %+v", first)
	}
	if len(first.Credentials) != 1 || first.Credentials[0].Name != "account_id" ||
		!first.Credentials[0].IsRequired || string(first.Credentials[0].Default) != "null" {
		t.Fatalf("unexpected credential metadata: %+v", first.Credentials)
	}
	second := items[1]
	if second.ID != 23 || second.Name != "South Fleet" || second.Slug != "south-fleet" ||
		second.IsIntegrated || second.WebsiteURL != "https://example.invalid/south" ||
		second.IconURL != "" || second.LogoURL != "https://example.invalid/logo.png" || second.Size != "regional" {
		t.Fatalf("unexpected directory vendor: %+v", second)
	}
}

func TestGetAllEmpty(t *testing.T) {
	service := NewServiceWithOptions("example-key", time.Second, "https://example.invalid")
	service.Client.Client.Transport = vendorTransport(func(*http.Request) (*http.Response, error) {
		return vendorResponse(http.StatusOK, `{"data":[]}`), nil
	})
	items, err := service.GetAll()
	if err != nil || len(items) != 0 {
		t.Fatalf("empty directory returned %v, %v", items, err)
	}
}

func TestGetAllErrors(t *testing.T) {
	transportError := errors.New("offline transport failed")
	for _, tc := range []struct {
		name      string
		status    int
		body      string
		transport error
		want      error
		message   string
	}{
		{name: "transport", transport: transportError, want: transportError},
		{name: "HTTP status", status: http.StatusServiceUnavailable, body: "unavailable", want: route4me.InvalidStatusCode},
		{name: "API error", status: http.StatusForbidden, body: `{"errors":["catalog unavailable"]}`, message: "catalog unavailable"},
		{name: "invalid JSON", status: http.StatusOK, body: `{"data":`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service := NewServiceWithOptions("example-key", time.Second, "https://example.invalid")
			service.Client.Client.Transport = vendorTransport(func(*http.Request) (*http.Response, error) {
				if tc.transport != nil {
					return nil, tc.transport
				}
				return vendorResponse(tc.status, tc.body), nil
			})
			items, err := service.GetAll()
			if err == nil || len(items) != 0 {
				t.Fatalf("GetAll returned %v, %v", items, err)
			}
			if tc.want != nil && !errors.Is(err, tc.want) {
				t.Fatalf("error = %v, want %v", err, tc.want)
			}
			if tc.message != "" && err.Error() != tc.message {
				t.Fatalf("error = %q, want %q", err, tc.message)
			}
		})
	}
}
