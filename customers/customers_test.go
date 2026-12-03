package customers

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/ioutil"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/route4me/route4me-go-sdk"
)

type customerTransport func(*http.Request) (*http.Response, error)

func (transport customerTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	return transport(request)
}

func TestCustomerConstructors(t *testing.T) {
	service := NewService("example-key")
	if service.Client == nil || service.Client.Client == nil || service.Client.BaseURL != BaseURL ||
		service.Client.APIKey != "example-key" || service.Client.Client.Timeout != route4me.DefaultTimeout {
		t.Fatal("default service settings were not preserved")
	}
	service = NewServiceWithOptions("custom-key", 7*time.Second, "https://example.invalid")
	if service.Client.BaseURL != "https://example.invalid" || service.Client.APIKey != "custom-key" ||
		service.Client.Client.Timeout != 7*time.Second {
		t.Fatal("custom service settings were not preserved")
	}
}

func TestCustomerOperations(t *testing.T) {
	name, empty, zero, page, perPage := "North Fleet", "", 0, 1, 10
	emptyContacts := []Contact{}
	for _, tc := range []struct {
		name     string
		method   string
		path     string
		body     string
		status   int
		response string
		want     string
		call     func(*Service) (string, error)
	}{
		{
			name: "create", method: http.MethodPost, path: customersEndpoint,
			body: `{"name":"North Fleet","status":0}`, status: http.StatusCreated,
			response: `{"customer_id":"c1","name":"North Fleet","status":0}`, want: "c1:North Fleet:0",
			call: func(service *Service) (string, error) {
				customer, err := service.Create(&Request{Name: &name, Status: &zero})
				if err != nil {
					return "", err
				}
				return fmt.Sprintf("%s:%s:%d", customer.ID, customer.Name, customer.Status), nil
			},
		},
		{
			name: "get escaped ID", method: http.MethodGet, path: customersEndpoint + "/north%2Fone%3Fx=1", status: http.StatusOK,
			response: `{"customer_id":"c1","contacts":[{"first_name":"Sam"}],"facilities":[{"facility_id":"f1","facility_name":"Depot"}]}`, want: "c1:Sam:f1",
			call: func(service *Service) (string, error) {
				customer, err := service.Get("north/one?x=1")
				if err != nil {
					return "", err
				}
				if len(customer.Contacts) != 1 || len(customer.Facilities) != 1 {
					return "", errors.New("missing detailed customer data")
				}
				return customer.ID + ":" + customer.Contacts[0].FirstName + ":" + customer.Facilities[0].ID, nil
			},
		},
		{
			name: "update zero and empty fields", method: http.MethodPut, path: customersEndpoint + "/c1",
			body: `{"external_id":"","status":0,"contacts":[]}`, status: http.StatusOK,
			response: `{"customer_id":"c1","external_id":"","status":0}`, want: "c1::0",
			call: func(service *Service) (string, error) {
				customer, err := service.Update("c1", &Request{ExternalID: &empty, Status: &zero, Contacts: &emptyContacts})
				if err != nil {
					return "", err
				}
				return fmt.Sprintf("%s:%s:%d", customer.ID, customer.ExternalID, customer.Status), nil
			},
		},
		{
			name: "delete no content", method: http.MethodDelete, path: customersEndpoint + "/c1", body: `{}`, status: http.StatusNoContent,
			call: func(service *Service) (string, error) { return "", service.Delete("c1") },
		},
		{
			name: "list JSON filters", method: http.MethodPost, path: customersEndpoint + "/list",
			body:   `{"page":1,"per_page":10,"filters":{"search_query":"North","status":[0]},"fields":["customer_id","name"],"order_by":["name"]}`,
			status: http.StatusOK, response: `{"items":[{"customer_id":"c1","name":"North Fleet","facilities":"Depot","contacts":[{"name":"Sam"}]}]}`, want: "c1:Depot:Sam",
			call: func(service *Service) (string, error) {
				items, err := service.List(&ListQuery{Page: &page, PerPage: &perPage, Filters: &Filters{SearchQuery: "North", Statuses: []int{0}}, Fields: []string{"customer_id", "name"}, OrderBy: []string{"name"}})
				if err != nil {
					return "", err
				}
				if len(items) != 1 || len(items[0].Contacts) != 1 {
					return "", errors.New("missing customer summary")
				}
				return items[0].ID + ":" + items[0].Facilities + ":" + items[0].Contacts[0].Name, nil
			},
		},
		{
			name: "list defaults", method: http.MethodPost, path: customersEndpoint + "/list", body: `{}`, status: http.StatusOK,
			response: `{"items":[]}`, want: "0",
			call: func(service *Service) (string, error) {
				items, err := service.List(nil)
				return fmt.Sprint(len(items)), err
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			requests := 0
			service := NewServiceWithOptions("example-key", time.Second, "https://example.invalid")
			service.Client.Client.Transport = customerTransport(func(request *http.Request) (*http.Response, error) {
				requests++
				if request.Method != tc.method || request.URL.Host != "example.invalid" || request.URL.EscapedPath() != tc.path {
					t.Errorf("unexpected request: %s %s", request.Method, request.URL)
				}
				wantQuery := url.Values{"api_key": {"example-key"}, "format": {"json"}}
				if got := request.URL.Query(); !reflect.DeepEqual(got, wantQuery) {
					t.Errorf("query = %v", got)
				}
				if tc.body == "" {
					if request.Body != nil && request.Body != http.NoBody {
						t.Error("GET unexpectedly has a body")
					}
				} else {
					if request.Header.Get("Content-Type") != "application/json" {
						t.Error("missing JSON content type")
					}
					var got, want interface{}
					if err := json.NewDecoder(request.Body).Decode(&got); err != nil {
						t.Fatal(err)
					}
					if err := json.Unmarshal([]byte(tc.body), &want); err != nil {
						t.Fatal(err)
					}
					if !reflect.DeepEqual(got, want) {
						t.Errorf("body = %v, want %v", got, want)
					}
				}
				return &http.Response{StatusCode: tc.status, Body: ioutil.NopCloser(strings.NewReader(tc.response))}, nil
			})
			got, err := tc.call(service)
			if err != nil || got != tc.want || requests != 1 {
				t.Fatalf("result = %q, %v after %d requests; want %q", got, err, requests, tc.want)
			}
		})
	}
}

type truncatedCustomerBody struct{}

func (truncatedCustomerBody) Read(buffer []byte) (int, error) {
	return copy(buffer, `{"customer_id":"c1"}`), io.ErrUnexpectedEOF
}

func (truncatedCustomerBody) Close() error { return nil }

func TestCustomerErrors(t *testing.T) {
	transportError := errors.New("offline transport failure")
	for _, tc := range []struct {
		name      string
		status    int
		body      string
		transport error
		truncated bool
		want      error
	}{
		{name: "transport", transport: transportError, want: transportError},
		{name: "truncated 201", status: http.StatusCreated, truncated: true, want: io.ErrUnexpectedEOF},
		{name: "truncated 200", status: http.StatusOK, truncated: true, want: io.ErrUnexpectedEOF},
		{name: "API error", status: http.StatusUnprocessableEntity, body: `{"errors":{"name":["required"]}}`, want: route4me.InvalidStatusCode},
		{name: "unexpected success", status: http.StatusAccepted, body: `{"customer_id":"c1"}`, want: route4me.InvalidStatusCode},
		{name: "invalid JSON", status: http.StatusCreated, body: `{`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service := NewServiceWithOptions("example-key", time.Second, "https://example.invalid")
			service.Client.Client.Transport = customerTransport(func(*http.Request) (*http.Response, error) {
				if tc.transport != nil {
					return nil, tc.transport
				}
				var body io.ReadCloser = ioutil.NopCloser(strings.NewReader(tc.body))
				if tc.truncated {
					body = truncatedCustomerBody{}
				}
				return &http.Response{StatusCode: tc.status, Body: body}, nil
			})
			customer, err := service.Create(&Request{})
			if err == nil || customer != nil {
				t.Fatalf("Create returned %v, %v", customer, err)
			}
			if tc.want != nil && !errors.Is(err, tc.want) {
				t.Fatalf("error = %v, want %v", err, tc.want)
			}
			if tc.want == route4me.InvalidStatusCode {
				var responseError *HTTPError
				if !errors.As(err, &responseError) || responseError.StatusCode != tc.status || string(responseError.Body) != tc.body {
					t.Fatalf("HTTP response not preserved: %v", err)
				}
			}
		})
	}
}

func TestCustomerInvalidInput(t *testing.T) {
	service := NewServiceWithOptions("example-key", time.Second, "https://example.invalid")
	service.Client.Client.Transport = customerTransport(func(*http.Request) (*http.Response, error) {
		t.Fatal("invalid input sent a request")
		return nil, nil
	})
	if _, err := service.Create(nil); err == nil {
		t.Error("nil create request accepted")
	}
	if _, err := service.Update("c1", nil); err == nil {
		t.Error("nil update request accepted")
	}
	if _, err := service.Update("", &Request{}); err == nil {
		t.Error("empty update ID accepted")
	}
	if _, err := service.Get(""); err == nil {
		t.Error("empty get ID accepted")
	}
	if err := service.Delete(""); err == nil {
		t.Error("empty delete ID accepted")
	}
}
