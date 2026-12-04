package orders_test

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
	"github.com/route4me/route4me-go-sdk/orders"
)

// platformFieldsFixture validates exactly one request and never delegates to
// a network transport, including when checking the published production host.
func platformFieldsFixture(baseURL, method, suffix, wantBody string, status int, response string) (*orders.V5Service, *updatesBody, *int) {
	var service *orders.V5Service
	if baseURL == "" {
		service = orders.NewV5Service("example-key")
		baseURL = orders.V5BaseURL
	} else {
		service = orders.NewV5ServiceWithOptions("example-key", 3*time.Second, baseURL)
	}
	wantURL, err := url.Parse(baseURL + "/api/v5.0/orders-platform/order-custom-user-fields" + suffix)
	if err != nil {
		panic(err)
	}
	body := &updatesBody{Reader: strings.NewReader(response)}
	calls := 0
	service.Client.Client.Transport = exampleTransport(func(request *http.Request) (*http.Response, error) {
		calls++
		if calls != 1 || request.Method != method || request.URL.Scheme != wantURL.Scheme || request.URL.Host != wantURL.Host ||
			request.URL.EscapedPath() != wantURL.EscapedPath() || !reflect.DeepEqual(request.URL.Query(), url.Values{"api_key": {"example-key"}, "format": {"json"}}) {
			return nil, errors.New("unexpected platform custom-field request")
		}
		if wantBody == "" {
			if request.Body != http.NoBody || request.ContentLength != 0 || request.Header.Get("Content-Type") != "" {
				return nil, errors.New("unexpected platform custom-field request body")
			}
		} else {
			if request.Body == nil || request.Header.Get("Content-Type") != "application/json" {
				return nil, errors.New("missing platform custom-field JSON body")
			}
			defer request.Body.Close()
			sent, err := io.ReadAll(request.Body)
			if err != nil || strings.TrimSpace(string(sent)) != wantBody || request.ContentLength != int64(len(sent)) {
				return nil, errors.New("unexpected platform custom-field JSON")
			}
		}
		return &http.Response{StatusCode: status, Body: body}, nil
	})
	return service, body, &calls
}

func TestOrderPlatformFieldsList(t *testing.T) {
	response := `{"data":[{"order_custom_field_uuid":"field-one","order_custom_field_name":"delivery_option","order_custom_field_label":"Delivery option","order_custom_field_type":"select","order_custom_field_value":"A","order_custom_field_type_info":{"allowed_values":["A","B"],"reference":9007199254740993}},{"order_custom_field_uuid":"field-two","order_custom_field_type_info":null},{"order_custom_field_uuid":"field-one","order_custom_field_type_info":{}}]}`
	for _, baseURL := range []string{"", "https://example.invalid/custom/modules"} {
		service, body, calls := platformFieldsFixture(baseURL, http.MethodGet, "", "", 200, response)
		client := service.Client.Client
		fields, err := service.GetPlatformCustomFields()
		if err != nil || len(fields) != 3 || *calls != 1 || !body.closed || fields[0].UUID != "field-one" || fields[1].UUID != "field-two" || fields[2].UUID != "field-one" ||
			fields[0].Name != "delivery_option" || fields[0].Label != "Delivery option" || fields[0].Type != "select" || fields[0].Value != "A" ||
			string(fields[0].TypeInfo) != `{"allowed_values":["A","B"],"reference":9007199254740993}` || string(fields[1].TypeInfo) != "null" || string(fields[2].TypeInfo) != "{}" {
			t.Fatalf("platform fields = (%v, %v)", fields, err)
		}
		wantTimeout := 3 * time.Second
		if baseURL == "" {
			wantTimeout = route4me.DefaultTimeout
		}
		if service.Client.Client != client || client.Timeout != wantTimeout {
			t.Fatal("platform listing changed its configured client")
		}
		fields[0].TypeInfo[0] = '['
		if string(fields[2].TypeInfo) != "{}" {
			t.Fatal("field metadata shares mutable storage")
		}
	}
	for _, tc := range []struct {
		body    string
		nilData bool
	}{
		{`{"data":[]}`, false}, {`{"data":null}`, true}, {`{}`, true},
	} {
		service, body, calls := platformFieldsFixture("https://example.invalid/modules", http.MethodGet, "", "", 200, tc.body)
		fields, err := service.GetPlatformCustomFields()
		if err != nil || len(fields) != 0 || (fields == nil) != tc.nilData || *calls != 1 || !body.closed {
			t.Fatalf("empty platform fields = (%v, %v)", fields, err)
		}
	}
}

func TestOrderPlatformFieldsUpdate(t *testing.T) {
	empty, fieldType := "", "select"
	for _, tc := range []struct {
		input *orders.PlatformCustomFieldParams
		body  string
	}{
		{&orders.PlatformCustomFieldParams{}, `{}`},
		{&orders.PlatformCustomFieldParams{Label: &empty, Type: &empty, TypeInfo: json.RawMessage(`null`)}, `{"order_custom_field_label":"","order_custom_field_type":"","order_custom_field_type_info":null}`},
		{&orders.PlatformCustomFieldParams{Type: &fieldType, TypeInfo: json.RawMessage(`{"allowed_values":["A","B"],"reference":9007199254740993}`)}, `{"order_custom_field_type":"select","order_custom_field_type_info":{"allowed_values":["A","B"],"reference":9007199254740993}}`},
		{&orders.PlatformCustomFieldParams{TypeInfo: json.RawMessage(`{}`)}, `{"order_custom_field_type_info":{}}`},
	} {
		before, err := json.Marshal(tc.input)
		if err != nil {
			t.Fatal(err)
		}
		service, body, calls := platformFieldsFixture("https://example.invalid/custom", http.MethodPut, "/field%2Fone%3Fx=1%23%25", tc.body, 200,
			`{"data":{"order_custom_field_uuid":"field/one?x=1#%","order_custom_field_type_info":{"number":9007199254740993}}}`)
		client := service.Client.Client
		field, err := service.UpdatePlatformCustomField("field/one?x=1#%", tc.input)
		if err != nil || field == nil || field.UUID != "field/one?x=1#%" || string(field.TypeInfo) != `{"number":9007199254740993}` || *calls != 1 || !body.closed {
			t.Fatalf("updated field = (%v, %v)", field, err)
		}
		after, err := json.Marshal(tc.input)
		if err != nil || string(before) != string(after) || service.Client.Client != client || client.Timeout != 3*time.Second {
			t.Fatal("update changed its input or configured client")
		}
	}
}

func TestOrderPlatformFieldsDelete(t *testing.T) {
	for _, response := range []string{`{"data":{"order_custom_field_uuid":"field-one"}}`, `{"Data":{"order_custom_field_uuid":"field-one"}}`} {
		service, body, calls := platformFieldsFixture("", http.MethodDelete, "/field-one", "", 200, response)
		field, err := service.DeletePlatformCustomField("field-one")
		if err != nil || field == nil || field.UUID != "field-one" || *calls != 1 || !body.closed {
			t.Fatalf("deleted field = (%v, %v)", field, err)
		}
	}
	for _, response := range []string{`{}`, `{"data":null}`} {
		service, body, calls := platformFieldsFixture("https://example.invalid/modules", http.MethodDelete, "/field-one", "", 200, response)
		if field, err := service.DeletePlatformCustomField("field-one"); err != nil || field != nil || *calls != 1 || !body.closed {
			t.Fatalf("missing returned field = (%v, %v)", field, err)
		}
	}
}

var platformFieldCalls = []struct {
	method, suffix, body string
	call                 func(*orders.V5Service) (bool, error)
}{
	{http.MethodGet, "", "", func(service *orders.V5Service) (bool, error) {
		fields, err := service.GetPlatformCustomFields()
		return fields == nil, err
	}},
	{http.MethodPut, "/field-one", `{}`, func(service *orders.V5Service) (bool, error) {
		field, err := service.UpdatePlatformCustomField("field-one", &orders.PlatformCustomFieldParams{})
		return field == nil, err
	}},
	{http.MethodDelete, "/field-one", "", func(service *orders.V5Service) (bool, error) {
		field, err := service.DeletePlatformCustomField("field-one")
		return field == nil, err
	}},
}

func TestOrderPlatformFieldsErrors(t *testing.T) {
	for _, operation := range platformFieldCalls {
		for _, response := range []string{"", "{", "null", "[]", `17`, `{} {}`, `{"data":17}`} {
			service, body, calls := platformFieldsFixture("https://example.invalid/modules", operation.method, operation.suffix, operation.body, 200, response)
			if isNil, err := operation.call(service); !isNil || err == nil || *calls != 1 || !body.closed {
				t.Fatalf("invalid field JSON = (%v, %v)", isNil, err)
			}
		}
		for _, status := range []int{201, 202, 204, 404, 500} {
			service, body, calls := platformFieldsFixture("https://example.invalid/modules", operation.method, operation.suffix, operation.body, status, `{}`)
			if isNil, err := operation.call(service); !isNil || !errors.Is(err, route4me.InvalidStatusCode) || *calls != 1 || !body.closed {
				t.Fatalf("HTTP failure = (%v, %v)", isNil, err)
			}
		}
		service, body, calls := platformFieldsFixture("https://example.invalid/modules", operation.method, operation.suffix, operation.body, 406, `{"errors":["synthetic validation failure"]}`)
		if isNil, err := operation.call(service); !isNil || err == nil || err.Error() != "synthetic validation failure" || *calls != 1 || !body.closed {
			t.Fatalf("API failure = (%v, %v)", isNil, err)
		}
		service, body, calls = platformFieldsFixture("https://example.invalid/modules", operation.method, operation.suffix, operation.body, 200, "")
		body.Reader = io.MultiReader(strings.NewReader(`{}`), updatesReadError{})
		if isNil, err := operation.call(service); !isNil || !errors.Is(err, io.ErrUnexpectedEOF) || *calls != 1 || !body.closed {
			t.Fatalf("read failure = (%v, %v)", isNil, err)
		}
		service, _, calls = platformFieldsFixture("https://example.invalid/modules", operation.method, operation.suffix, operation.body, 200, "")
		failure := errors.New("synthetic platform field transport failure")
		service.Client.Client.Transport = exampleTransport(func(*http.Request) (*http.Response, error) {
			*calls++
			return nil, failure
		})
		if isNil, err := operation.call(service); !isNil || !errors.Is(err, failure) || *calls != 1 {
			t.Fatalf("transport failure = (%v, %v)", isNil, err)
		}
	}
	service, _, calls := platformFieldsFixture("https://example.invalid/modules", "", "", "", 200, "")
	if field, err := service.UpdatePlatformCustomField("field-one", nil); field != nil || err == nil {
		t.Fatal("nil update parameters accepted")
	}
	for _, uuid := range []string{"", ".", ".."} {
		if field, err := service.UpdatePlatformCustomField(uuid, &orders.PlatformCustomFieldParams{}); field != nil || err == nil {
			t.Fatal("invalid update UUID accepted")
		}
		if field, err := service.DeletePlatformCustomField(uuid); field != nil || err == nil {
			t.Fatal("invalid delete UUID accepted")
		}
	}
	if field, err := service.UpdatePlatformCustomField("field-one", &orders.PlatformCustomFieldParams{TypeInfo: json.RawMessage(`{`)}); field != nil || err == nil {
		t.Fatal("malformed metadata accepted")
	}
	if *calls != 0 {
		t.Fatal("invalid input reached the transport")
	}
}

func ExampleV5Service_GetPlatformCustomFields() {
	service, _, _ := platformFieldsFixture("https://example.invalid/modules", http.MethodGet, "", "", 200,
		`{"data":[{"order_custom_field_uuid":"field-one","order_custom_field_name":"delivery_option"}]}`)
	fields, err := service.GetPlatformCustomFields()
	if err != nil {
		fmt.Println("List platform fields failed:", err)
		return
	}
	for _, field := range fields {
		fmt.Println(field.UUID, field.Name)
	}
	// Output: field-one delivery_option
}

func ExampleV5Service_UpdatePlatformCustomField() {
	label := "Delivery choice"
	service, _, _ := platformFieldsFixture("https://example.invalid/modules", http.MethodPut, "/field-one", `{"order_custom_field_label":"Delivery choice"}`, 200,
		`{"data":{"order_custom_field_uuid":"field-one","order_custom_field_label":"Delivery choice"}}`)
	field, err := service.UpdatePlatformCustomField("field-one", &orders.PlatformCustomFieldParams{Label: &label})
	if err != nil {
		fmt.Println("Update platform field failed:", err)
		return
	}
	if field != nil {
		fmt.Println(field.UUID, field.Label)
	}
	// Output: field-one Delivery choice
}

func ExampleV5Service_DeletePlatformCustomField() {
	service, _, _ := platformFieldsFixture("https://example.invalid/modules", http.MethodDelete, "/field-one", "", 200,
		`{"data":{"order_custom_field_uuid":"field-one"}}`)
	field, err := service.DeletePlatformCustomField("field-one")
	if err != nil {
		fmt.Println("Delete platform field failed:", err)
		return
	}
	if field != nil {
		fmt.Println("Returned definition:", field.UUID)
	}
	// Output: Returned definition: field-one
}
