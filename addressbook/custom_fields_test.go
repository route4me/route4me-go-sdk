package addressbook_test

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
	"github.com/route4me/route4me-go-sdk/addressbook"
)

type contactListFixture struct {
	path     string
	response string
	status   int
	header   http.Header
	err      error
	body     io.ReadCloser
	calls    int
}

// This transport checks the complete request and never delegates to a network.
func (fixture *contactListFixture) RoundTrip(request *http.Request) (*http.Response, error) {
	fixture.calls++
	if request.Body != nil {
		defer request.Body.Close()
		body, err := io.ReadAll(request.Body)
		if err != nil || len(body) != 0 {
			return nil, errors.New("unexpected contact list request body")
		}
	}
	if fixture.calls != 1 || request.Method != http.MethodGet || request.URL.Scheme != "https" ||
		request.URL.Host != "example.invalid" || request.URL.EscapedPath() != "/modules/api/v5.0/address-book/addresses/"+fixture.path ||
		request.ContentLength != 0 || request.Header.Get("Content-Type") != "" ||
		!reflect.DeepEqual(request.URL.Query(), url.Values{"api_key": {"example-key"}, "format": {"json"}}) {
		return nil, errors.New("unexpected contact list request")
	}
	if fixture.err != nil {
		return nil, fixture.err
	}
	body := fixture.body
	if body == nil {
		body = io.NopCloser(strings.NewReader(fixture.response))
	}
	return &http.Response{StatusCode: fixture.status, Header: fixture.header, Body: body, Request: request}, nil
}

func contactListService(path, response string) (*addressbook.V5Service, *contactListFixture) {
	service := addressbook.NewV5ServiceWithOptions("example-key", 3*time.Second, "https://example.invalid/modules")
	fixture := &contactListFixture{path: path, response: response, status: http.StatusOK}
	service.Client.Client.Transport = fixture
	return service, fixture
}

func customFieldsService(response string) (*addressbook.V5Service, *contactListFixture) {
	return contactListService("custom-fields", response)
}

func ExampleV5Service_GetCustomFields() {
	// The example replaces the transport with a synthetic response and exact
	// request checks. Use NewV5Service(apiKey) for the configured account.
	service, _ := customFieldsService(`{"custom_fields":[{"label":"Address","value":"address_1","kind":"static","type":"string","operators_exclude":[]},{"label":"Delivery code","value":"delivery_code","kind":"dynamic","type":"string","operators_exclude":["greater"]}]}`)
	fields, err := service.GetCustomFields()
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, field := range fields {
		fmt.Println(field.Label, field.Value, field.Kind)
	}
	// Output:
	// Address address_1 static
	// Delivery code delivery_code dynamic
}

func TestV5AddressBookCustomFields(t *testing.T) {
	service, fixture := customFieldsService(`{"custom_fields":[{"label":"Address","value":"address_1","kind":"static","type":"string","operators_exclude":[]},{"label":"Delivery code","value":"delivery_code","kind":"dynamic","type":"string","operators_exclude":["greater","less"]},{"label":"","value":"","kind":"future-kind","type":"future-type","operators_exclude":null}],"future_metadata":true}`)
	client := service.Client.Client
	fields, err := service.GetCustomFields()
	want := []addressbook.CustomField{
		{Label: "Address", Value: "address_1", Kind: "static", Type: "string", OperatorsExclude: []string{}},
		{Label: "Delivery code", Value: "delivery_code", Kind: "dynamic", Type: "string", OperatorsExclude: []string{"greater", "less"}},
		{Kind: "future-kind", Type: "future-type"},
	}
	if err != nil || !reflect.DeepEqual(fields, want) || fixture.calls != 1 {
		t.Fatalf("custom fields = %+v, error = %v; calls = %d", fields, err, fixture.calls)
	}
	if service.Client.Client != client || client.Transport != fixture || client.Timeout != 3*time.Second {
		t.Fatal("configured client, transport or timeout changed")
	}
	for _, tc := range []struct {
		response string
		want     []addressbook.CustomField
	}{
		{`{"custom_fields":[]}`, []addressbook.CustomField{}},
		{`{"custom_fields":null}`, nil},
		{`{}`, nil},
		{`null`, nil},
	} {
		service, fixture := customFieldsService(tc.response)
		fields, err := service.GetCustomFields()
		if err != nil || !reflect.DeepEqual(fields, tc.want) || fixture.calls != 1 {
			t.Fatalf("response %s decoded to %+v, %v", tc.response, fields, err)
		}
	}
}

type customFieldsBody struct {
	io.Reader
	closed bool
}

func (body *customFieldsBody) Close() error { body.closed = true; return nil }

type customFieldsReadError struct{}

func (customFieldsReadError) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestV5AddressBookCustomFieldsErrors(t *testing.T) {
	transportError := errors.New("synthetic custom-fields transport failure")
	for _, tc := range []struct {
		name      string
		status    int
		response  string
		readError bool
	}{
		{"transport", 0, "", false},
		{"created", 201, `{}`, false},
		{"queued", 202, `{}`, false},
		{"no content", 204, "", false},
		{"rejected", 400, `{"error":"synthetic rejection"}`, false},
		{"unavailable", 503, "unavailable", false},
		{"syntax", 200, `{`, false},
		{"wrong envelope", 200, `[]`, false},
		{"wrong fields", 200, `{"custom_fields":{}}`, false},
		{"wrong field type", 200, `{"custom_fields":[{"label":17}]}`, false},
		{"read", 200, "partial", true},
		{"error body read", 503, "partial", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service, fixture := customFieldsService(tc.response)
			fixture.status = tc.status
			body := &customFieldsBody{Reader: strings.NewReader(tc.response)}
			fixture.body = body
			if tc.name == "transport" {
				fixture.err = transportError
			}
			if tc.readError {
				body.Reader = io.MultiReader(body.Reader, customFieldsReadError{})
			}
			fields, err := service.GetCustomFields()
			if fields != nil || err == nil || fixture.calls != 1 {
				t.Fatalf("fields = %+v, error = %v; calls = %d", fields, err, fixture.calls)
			}
			if tc.name != "transport" && !body.closed {
				t.Fatal("response body was not closed")
			}
			switch {
			case tc.name == "transport":
				if !errors.Is(err, transportError) {
					t.Fatalf("transport error changed: %v", err)
				}
			case tc.readError:
				if !errors.Is(err, io.ErrUnexpectedEOF) {
					t.Fatalf("read error changed: %v", err)
				}
			case tc.status != http.StatusOK:
				var statusError *addressbook.HTTPError
				if !errors.Is(err, route4me.InvalidStatusCode) || !errors.As(err, &statusError) || statusError.StatusCode != tc.status || string(statusError.Body) != tc.response {
					t.Fatalf("status or response body lost: %v", err)
				}
			case tc.name == "syntax":
				var syntaxError *json.SyntaxError
				if !errors.As(err, &syntaxError) {
					t.Fatalf("JSON syntax error changed: %v", err)
				}
			default:
				var typeError *json.UnmarshalTypeError
				if !errors.As(err, &typeError) {
					t.Fatalf("JSON type error changed: %v", err)
				}
			}
		})
	}
}
