package orders_test

import (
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
	"github.com/route4me/route4me-go-sdk/orders"
)

// v5CustomFieldsFixture never delegates to a network transport, even when
// validating the default production host. Every response is synthetic.
func v5CustomFieldsFixture(baseURL string, status int, response string, failure error) (*orders.V5Service, *updatesBody, *int) {
	var service *orders.V5Service
	if baseURL == "" {
		service = orders.NewV5Service("example-key")
		baseURL = "https://wh.route4me.com/modules"
	} else {
		service = orders.NewV5ServiceWithOptions("example-key", 3*time.Second, baseURL)
	}
	wantURL, err := url.Parse(baseURL + "/api/v5.0/order-custom-user-fields")
	if err != nil {
		panic(err)
	}
	body := &updatesBody{Reader: strings.NewReader(response)}
	calls := 0
	service.Client.Client.Transport = exampleTransport(func(request *http.Request) (*http.Response, error) {
		calls++
		if calls != 1 || request.Method != http.MethodGet || request.URL.Scheme != wantURL.Scheme ||
			request.URL.Host != wantURL.Host || request.URL.EscapedPath() != wantURL.EscapedPath() ||
			!reflect.DeepEqual(request.URL.Query(), url.Values{"api_key": {"example-key"}, "format": {"json"}}) ||
			request.Body != http.NoBody || request.ContentLength != 0 || request.Header.Get("Content-Type") != "" {
			return nil, errors.New("unexpected v5 order custom-field request")
		}
		if failure != nil {
			return nil, failure
		}
		return &http.Response{StatusCode: status, Body: body}, nil
	})
	return service, body, &calls
}

func TestOrderV5CustomFieldsResponse(t *testing.T) {
	response := `{"data":[{"order_custom_field_id":9007199254740993,"root_owner_member_id":9007199254740995,"order_custom_field_name":"delivery_option","order_custom_field_label":"Delivery option","order_custom_field_type":"select","order_custom_field_type_info":{"short_label":"Option","allowed_values":["A","B"],"reference":9007199254740997}},{"order_custom_field_id":2,"order_custom_field_type_info":["fragile","priority"]},{"order_custom_field_id":9007199254740993,"order_custom_field_type_info":null}]}`
	for _, baseURL := range []string{"", "https://example.invalid/custom/modules"} {
		service, body, calls := v5CustomFieldsFixture(baseURL, 200, response, nil)
		client := service.Client.Client
		fields, err := service.GetCustomFields()
		if err != nil || len(fields) != 3 || *calls != 1 || !body.closed {
			t.Fatalf("fields = (%v, %v), calls=%d, closed=%v", fields, err, *calls, body.closed)
		}
		if fields[0].ID.String() != "9007199254740993" || fields[0].RootOwnerMemberID.String() != "9007199254740995" ||
			fields[0].Name != "delivery_option" || fields[0].Label != "Delivery option" || fields[0].Type != "select" ||
			string(fields[0].TypeInfo) != `{"short_label":"Option","allowed_values":["A","B"],"reference":9007199254740997}` ||
			fields[1].ID.String() != "2" || string(fields[1].TypeInfo) != `["fragile","priority"]` ||
			fields[2].ID != fields[0].ID || string(fields[2].TypeInfo) != "null" {
			t.Fatalf("response fields, precision or order changed: %v", fields)
		}
		wantTimeout := 3 * time.Second
		if baseURL == "" {
			wantTimeout = route4me.DefaultTimeout
		}
		if service.Client.Client != client || client.Timeout != wantTimeout {
			t.Fatal("configured HTTP client or timeout changed")
		}
	}
}

func TestOrderV5CustomFieldsEmpty(t *testing.T) {
	for _, tc := range []struct {
		body    string
		nilData bool
	}{
		{`{"data":[]}`, false},
		{`{"data":null}`, true},
		{`{}`, true},
	} {
		service, body, calls := v5CustomFieldsFixture("https://example.invalid/modules", 200, tc.body, nil)
		fields, err := service.GetCustomFields()
		if err != nil || len(fields) != 0 || (fields == nil) != tc.nilData || *calls != 1 || !body.closed {
			t.Fatalf("empty data = (%v, %v)", fields, err)
		}
	}
}

func TestOrderV5CustomFieldsErrors(t *testing.T) {
	for _, response := range []string{"", "{", `{} {}`, `[]`, `{"data":{}}`, `{"data":[17]}`, `{"data":[{"order_custom_field_id":"not-a-number"}]}`} {
		service, body, _ := v5CustomFieldsFixture("https://example.invalid/modules", 200, response, nil)
		if fields, err := service.GetCustomFields(); fields != nil || err == nil || !body.closed {
			t.Fatalf("invalid JSON = (%v, %v)", fields, err)
		}
	}
	for _, status := range []int{201, 202, 204, 404, 500} {
		service, body, _ := v5CustomFieldsFixture("https://example.invalid/modules", status, `{"status":false}`, nil)
		if fields, err := service.GetCustomFields(); fields != nil || !errors.Is(err, route4me.InvalidStatusCode) || !body.closed {
			t.Fatalf("HTTP %d = (%v, %v)", status, fields, err)
		}
	}
	service, body, _ := v5CustomFieldsFixture("https://example.invalid/modules", 406, `{"errors":["synthetic validation error"]}`, nil)
	if fields, err := service.GetCustomFields(); fields != nil || err == nil || err.Error() != "synthetic validation error" || !body.closed {
		t.Fatalf("API error = (%v, %v)", fields, err)
	}
	service, body, _ = v5CustomFieldsFixture("https://example.invalid/modules", 200, "", nil)
	body.Reader = io.MultiReader(strings.NewReader(`{"data":[]}`), updatesReadError{})
	if fields, err := service.GetCustomFields(); fields != nil || !errors.Is(err, io.ErrUnexpectedEOF) || !body.closed {
		t.Fatalf("read failure = (%v, %v)", fields, err)
	}
	failure := errors.New("synthetic transport failure")
	service, _, calls := v5CustomFieldsFixture("https://example.invalid/modules", 200, "", failure)
	if fields, err := service.GetCustomFields(); fields != nil || !errors.Is(err, failure) || *calls != 1 {
		t.Fatalf("transport failure = (%v, %v)", fields, err)
	}
}

func ExampleV5Service_GetCustomFields() {
	// This synthetic transport keeps the example offline. In an application,
	// initialize orders.NewV5Service with your API key to use the published host.
	service, _, _ := v5CustomFieldsFixture("https://example.invalid/modules", 200,
		`{"data":[{"order_custom_field_id":101,"order_custom_field_name":"requires_signature","order_custom_field_label":"Signature required","order_custom_field_type":"checkbox"}]}`, nil)
	fields, err := service.GetCustomFields()
	if err != nil {
		fmt.Println("List v5 custom fields failed:", err)
		return
	}
	for _, field := range fields {
		fmt.Printf("%s: %s (%s)\n", field.ID, field.Name, field.Type)
	}
	// Output: 101: requires_signature (checkbox)
}
