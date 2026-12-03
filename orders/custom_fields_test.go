package orders_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/route4me/route4me-go-sdk/orders"
)

const customFieldExamplePath = "/api.v4/order_custom_user_fields.php"

// These examples use the same strict in-memory transport as the order examples.
// In an application, initialize orders.Service.Client with
// route4me.NewClient(apiKey). The examples do not contact a provider.
func ExampleService_CreateCustomField() {
	service := newExampleServiceAtPath(http.MethodPost, customFieldExamplePath, nil,
		`{"order_custom_field_name":"requires_signature","order_custom_field_label":"Signature required","order_custom_field_type":"checkbox","order_custom_field_type_info":{"short_label":"Sign"}}`,
		`{"result":"OK","affected":1,"data":{"order_custom_field_id":101,"order_custom_field_name":"requires_signature","order_custom_field_label":"Signature required","order_custom_field_type":"checkbox"}}`)
	name, label, fieldType := "requires_signature", "Signature required", "checkbox"
	result, err := service.CreateCustomField(&orders.CustomFieldParams{
		Name: &name, Label: &label, Type: &fieldType,
		TypeInfo: json.RawMessage(`{"short_label":"Sign"}`),
	})
	if err != nil {
		fmt.Println("Create custom field failed:", err)
		return
	}
	fmt.Printf("%s: affected %d\n", result.Result, result.Affected)
	if result.Data != nil {
		fmt.Printf("%s: %s\n", result.Data.ID, result.Data.Label)
	}

	// Output:
	// OK: affected 1
	// 101: Signature required
}

// UpdateCustomField uses a non-nil pointer to explicitly clear a field's label.
func ExampleService_UpdateCustomField() {
	service := newExampleServiceAtPath(http.MethodPut, customFieldExamplePath, nil,
		`{"order_custom_field_id":101,"order_custom_field_label":""}`,
		`{"result":"OK","affected":1,"data":{"order_custom_field_id":"101","order_custom_field_label":""}}`)
	label := ""
	result, err := service.UpdateCustomField(&orders.CustomFieldParams{ID: 101, Label: &label})
	if err != nil {
		fmt.Println("Update custom field failed:", err)
		return
	}
	fmt.Printf("%s: affected %d\n", result.Result, result.Affected)
	if result.Data != nil {
		fmt.Printf("%s label: %q\n", result.Data.ID, result.Data.Label)
	}

	// Output:
	// OK: affected 1
	// 101 label: ""
}

// DeleteCustomField sends the numeric definition ID in the DELETE JSON body.
func ExampleService_DeleteCustomField() {
	service := newExampleServiceAtPath(http.MethodDelete, customFieldExamplePath, nil,
		`{"order_custom_field_id":101}`, `{"result":"OK","affected":1}`)
	result, err := service.DeleteCustomField(101)
	if err != nil {
		fmt.Println("Delete custom field failed:", err)
		return
	}
	fmt.Printf("%s: affected %d\n", result.Result, result.Affected)

	// Output:
	// OK: affected 1
}

// GetCustomFields reads the bare array returned by the legacy v4 endpoint.
func ExampleService_GetCustomFields() {
	service := newExampleServiceAtPath(http.MethodGet, customFieldExamplePath, nil, "",
		`[{"order_custom_field_id":101,"order_custom_field_name":"requires_signature","order_custom_field_label":"Signature required","order_custom_field_type":"checkbox","order_custom_field_value":"1"}]`)
	fields, err := service.GetCustomFields()
	if err != nil {
		fmt.Println("List custom fields failed:", err)
		return
	}
	for _, field := range fields {
		fmt.Printf("%s: %s (%s)\n", field.ID, field.Name, field.Type)
	}

	// Output:
	// 101: requires_signature (checkbox)
}

type customFieldFixture struct {
	base         http.RoundTripper
	calls        int
	status       int
	transportErr error
}

func newCustomFieldFixture(method, body, response string) (*orders.Service, *customFieldFixture) {
	service := newExampleServiceAtPath(method, customFieldExamplePath, nil, body, response)
	fixture := &customFieldFixture{base: service.Client.Client.Transport, status: http.StatusOK}
	service.Client.Client.Transport = fixture
	return service, fixture
}

func (fixture *customFieldFixture) RoundTrip(request *http.Request) (*http.Response, error) {
	fixture.calls++
	response, err := fixture.base.RoundTrip(request)
	if err != nil {
		return nil, err
	}
	if fixture.transportErr != nil {
		response.Body.Close()
		return nil, fixture.transportErr
	}
	response.StatusCode = fixture.status
	return response, nil
}

func TestOrderCustomFieldsResponseValues(t *testing.T) {
	service, fixture := newCustomFieldFixture(http.MethodGet, "",
		`[{"order_custom_field_id":9223372036854775807,"root_owner_member_id":9223372036854775806,"order_custom_field_name":"requires_signature","order_custom_field_label":"Signature required","order_custom_field_type":"checkbox","order_custom_field_value":"1","order_custom_field_type_info":{"short_label":"Sign","allowed_values":["yes","no"]}},{"order_custom_field_id":"9223372036854775807","root_owner_member_id":"9223372036854775806","order_custom_field_type_info":null}]`)
	fields, err := service.GetCustomFields()
	if err != nil || len(fields) != 2 || fixture.calls != 1 {
		t.Fatalf("fields = %#v, calls = %d, error = %v", fields, fixture.calls, err)
	}
	for _, field := range fields {
		if field.ID.String() != "9223372036854775807" || field.RootOwnerMemberID.String() != "9223372036854775806" {
			t.Errorf("identifier precision lost: %#v", field)
		}
	}
	if fields[0].Name != "requires_signature" || fields[0].Label != "Signature required" || fields[0].Type != "checkbox" || fields[0].Value != "1" {
		t.Fatalf("definition fields lost: %#v", fields[0])
	}
	if string(fields[0].TypeInfo) != `{"short_label":"Sign","allowed_values":["yes","no"]}` || string(fields[1].TypeInfo) != "null" {
		t.Fatalf("type metadata changed: %s; %s", fields[0].TypeInfo, fields[1].TypeInfo)
	}
	for _, response := range []string{`[]`, `null`} {
		service, fixture = newCustomFieldFixture(http.MethodGet, "", response)
		fields, err = service.GetCustomFields()
		if err != nil || len(fields) != 0 || fixture.calls != 1 {
			t.Errorf("empty list %s: fields = %#v, calls = %d, error = %v", response, fields, fixture.calls, err)
		}
	}
}

func TestOrderCustomFieldsExplicitValues(t *testing.T) {
	empty := ""
	zero := int64(0)
	for _, method := range []string{http.MethodPost, http.MethodPut} {
		t.Run(method, func(t *testing.T) {
			params := &orders.CustomFieldParams{ID: 101, Name: &empty, Label: &empty, Type: &empty, RootOwnerMemberID: &zero, TypeInfo: json.RawMessage(`null`)}
			service, fixture := newCustomFieldFixture(method,
				`{"order_custom_field_id":101,"order_custom_field_name":"","order_custom_field_label":"","order_custom_field_type":"","root_owner_member_id":0,"order_custom_field_type_info":null}`,
				`{"result":"OK","affected":1,"data":{"order_custom_field_id":101}}`)
			var result *orders.CustomFieldResult
			var err error
			if method == http.MethodPost {
				result, err = service.CreateCustomField(params)
			} else {
				result, err = service.UpdateCustomField(params)
			}
			if err != nil || result == nil || result.Result != "OK" || result.Affected != 1 || fixture.calls != 1 {
				t.Fatalf("result = %#v, calls = %d, error = %v", result, fixture.calls, err)
			}
			if empty != "" || zero != 0 || params.Name != &empty || params.Label != &empty || params.Type != &empty || params.RootOwnerMemberID != &zero || string(params.TypeInfo) != "null" {
				t.Fatal("caller parameters were changed")
			}
		})
	}
}

func TestOrderCustomFieldsMutationResults(t *testing.T) {
	const id int64 = 9223372036854775807
	responses := []struct {
		name, body, result string
		affected           int
		hasData            bool
	}{
		{"numeric IDs", `{"result":"OK","affected":1,"data":{"order_custom_field_id":9223372036854775807,"root_owner_member_id":9223372036854775806,"order_custom_field_type_info":{"short_label":"Sign"}}}`, "OK", 1, true},
		{"quoted IDs", `{"result":"OK","affected":1,"data":{"order_custom_field_id":"9223372036854775807","root_owner_member_id":"9223372036854775806","order_custom_field_type_info":{"short_label":"Sign"}}}`, "OK", 1, true},
		{"missing data", `{"result":"OK","affected":1}`, "OK", 1, false},
		{"reported failure", `{"result":"ERROR","affected":0,"data":null}`, "ERROR", 0, false},
	}
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete} {
		for _, response := range responses {
			t.Run(method+"/"+response.name, func(t *testing.T) {
				service, fixture := newCustomFieldFixture(method, `{"order_custom_field_id":9223372036854775807}`, response.body)
				var result *orders.CustomFieldResult
				var err error
				switch method {
				case http.MethodPost:
					result, err = service.CreateCustomField(&orders.CustomFieldParams{ID: id})
				case http.MethodPut:
					result, err = service.UpdateCustomField(&orders.CustomFieldParams{ID: id})
				case http.MethodDelete:
					result, err = service.DeleteCustomField(id)
				}
				if err != nil || result == nil || fixture.calls != 1 {
					t.Fatalf("result = %#v, calls = %d, error = %v", result, fixture.calls, err)
				}
				if result.Result != response.result || result.Affected != response.affected {
					t.Fatalf("mutation status changed: %#v", result)
				}
				if response.hasData {
					if result.Data == nil || result.Data.ID.String() != "9223372036854775807" || result.Data.RootOwnerMemberID.String() != "9223372036854775806" || string(result.Data.TypeInfo) != `{"short_label":"Sign"}` {
						t.Fatalf("mutation result lost data: %#v", result)
					}
				} else if result.Data != nil {
					t.Fatalf("unexpected mutation data: %#v", result.Data)
				}
			})
		}
	}
}

func TestOrderCustomFieldsInvalidInput(t *testing.T) {
	service, fixture := newCustomFieldFixture("", "", "")
	checks := []func() (*orders.CustomFieldResult, error){
		func() (*orders.CustomFieldResult, error) { return service.CreateCustomField(nil) },
		func() (*orders.CustomFieldResult, error) { return service.UpdateCustomField(nil) },
		func() (*orders.CustomFieldResult, error) {
			return service.UpdateCustomField(&orders.CustomFieldParams{})
		},
		func() (*orders.CustomFieldResult, error) {
			return service.UpdateCustomField(&orders.CustomFieldParams{ID: -1})
		},
		func() (*orders.CustomFieldResult, error) { return service.DeleteCustomField(0) },
		func() (*orders.CustomFieldResult, error) { return service.DeleteCustomField(-1) },
		func() (*orders.CustomFieldResult, error) {
			return service.CreateCustomField(&orders.CustomFieldParams{TypeInfo: json.RawMessage(`{`)})
		},
		func() (*orders.CustomFieldResult, error) {
			return service.UpdateCustomField(&orders.CustomFieldParams{ID: 101, TypeInfo: json.RawMessage(`{`)})
		},
	}
	for i, check := range checks {
		if result, err := check(); err == nil || result != nil {
			t.Errorf("invalid input %d: result = %#v, error = %v", i, result, err)
		}
	}
	if fixture.calls != 0 {
		t.Fatalf("invalid input sent %d requests", fixture.calls)
	}
}

func TestOrderCustomFieldsErrors(t *testing.T) {
	operations := []struct {
		name, method, body string
		call               func(*orders.Service) error
	}{
		{name: "list", method: http.MethodGet,
			call: func(service *orders.Service) error { _, err := service.GetCustomFields(); return err }},
		{name: "create", method: http.MethodPost, body: `{}`,
			call: func(service *orders.Service) error {
				_, err := service.CreateCustomField(&orders.CustomFieldParams{})
				return err
			}},
		{name: "update", method: http.MethodPut, body: `{"order_custom_field_id":101}`,
			call: func(service *orders.Service) error {
				_, err := service.UpdateCustomField(&orders.CustomFieldParams{ID: 101})
				return err
			}},
		{name: "delete", method: http.MethodDelete, body: `{"order_custom_field_id":101}`,
			call: func(service *orders.Service) error { _, err := service.DeleteCustomField(101); return err }},
	}
	transportErr := errors.New("synthetic custom-field transport failure")
	for _, operation := range operations {
		for _, failure := range []string{"transport", "http", "invalid JSON", "wrong shape"} {
			t.Run(operation.name+"/"+failure, func(t *testing.T) {
				response := "{"
				if failure == "http" {
					response = `{"errors":["custom field unavailable"]}`
				} else if failure == "wrong shape" {
					response = `[]`
					if operation.method == http.MethodGet {
						response = `{}`
					}
				}
				service, fixture := newCustomFieldFixture(operation.method, operation.body, response)
				if failure == "transport" {
					fixture.transportErr = transportErr
				} else if failure == "http" {
					fixture.status = http.StatusBadRequest
				}
				err := operation.call(service)
				if err == nil || fixture.calls != 1 {
					t.Fatalf("calls = %d, error = %v", fixture.calls, err)
				}
				switch failure {
				case "transport":
					if !errors.Is(err, transportErr) {
						t.Fatalf("transport error was lost: %v", err)
					}
				case "http":
					if err.Error() != "custom field unavailable" {
						t.Fatalf("API error was lost: %v", err)
					}
				case "invalid JSON":
					var syntaxErr *json.SyntaxError
					if !errors.As(err, &syntaxErr) {
						t.Fatalf("expected JSON syntax error, got %v", err)
					}
				case "wrong shape":
					var typeErr *json.UnmarshalTypeError
					if !errors.As(err, &typeErr) {
						t.Fatalf("expected JSON type error, got %v", err)
					}
				}
			})
		}
	}
}
