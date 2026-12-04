package orders_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/orders"
)

func fieldCreateFixture(wantBody string, status int, response io.Reader) (*orders.V5Service, *updatesBody, *int) {
	return ordersPostFixture("/api/v5.0/orders-platform/order-custom-user-fields", wantBody, status, response)
}

func ordersPostFixture(path, wantBody string, status int, response io.Reader) (*orders.V5Service, *updatesBody, *int) {
	s := orders.NewV5ServiceWithOptions("example +&", 3*time.Second, "https://example.invalid/modules")
	body := &updatesBody{Reader: response}
	calls := 0
	s.Client.Client.Transport = exampleTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Body == nil {
			return nil, errors.New("missing create field request body")
		}
		defer r.Body.Close()
		sent, err := io.ReadAll(r.Body)
		if err != nil || string(sent) != wantBody || r.ContentLength != int64(len(sent)) || r.GetBody != nil {
			return nil, errors.New("unexpected create field payload")
		}
		if calls != 1 || r.Method != http.MethodPost || r.URL.Scheme != "https" || r.URL.Host != "example.invalid" ||
			r.URL.Path != "/modules"+path || r.URL.RawQuery != "api_key=example+%2B%26" ||
			r.Header.Get("Accept") != "application/json" || r.Header.Get("Content-Type") != "application/json" {
			return nil, errors.New("unexpected create field request")
		}
		return &http.Response{StatusCode: status, Header: http.Header{"Location": {"https://redirect.invalid/"}}, Body: body}, nil
	})
	return s, body, &calls
}

func TestOrderPlatformFieldsCreate(t *testing.T) {
	name, empty, kind := "size", "", "select"
	meta := json.RawMessage(`{"enabled":false,"limit":9007199254740993}`)
	for _, tc := range []struct {
		input  orders.PlatformCustomFieldCreate
		want   string
		status int
	}{
		{orders.PlatformCustomFieldCreate{}, `{}`, 200},
		{orders.PlatformCustomFieldCreate{Name: &empty, PlatformCustomFieldParams: orders.PlatformCustomFieldParams{TypeInfo: json.RawMessage("null")}},
			`{"order_custom_field_name":"","order_custom_field_type_info":null}`, 201},
		{orders.PlatformCustomFieldCreate{Name: &name, PlatformCustomFieldParams: orders.PlatformCustomFieldParams{Label: &empty, Type: &kind, TypeInfo: meta}},
			`{"order_custom_field_name":"size","order_custom_field_label":"","order_custom_field_type":"select","order_custom_field_type_info":{"enabled":false,"limit":9007199254740993}}`, 201},
	} {
		s, body, calls := fieldCreateFixture(tc.want, tc.status, strings.NewReader(`{"data":{"order_custom_field_uuid":"field-one","order_custom_field_type_info":{"id":9007199254740993}}}`))
		configured := s.Client.Client
		result, err := s.CreatePlatformCustomField(&tc.input)
		if err != nil || result == nil || result.UUID != "field-one" || string(result.TypeInfo) != `{"id":9007199254740993}` || *calls != 1 || !body.closed {
			t.Fatalf("create field = (%v, %v), calls %d, closed %t", result, err, *calls, body.closed)
		}
		after, err := json.Marshal(tc.input)
		if err != nil || string(after) != tc.want || s.Client.Client != configured || configured.CheckRedirect != nil || configured.Timeout != 3*time.Second {
			t.Fatal("field creation changed the input or client")
		}
	}
}

func TestOrderPlatformFieldsCreateErrors(t *testing.T) {
	input := &orders.PlatformCustomFieldCreate{}
	for _, response := range []string{"null", "{}", `{"data":null}`, `{"data":[]}`, `{"data":`} {
		s, body, calls := fieldCreateFixture("{}", 200, strings.NewReader(response))
		result, err := s.CreatePlatformCustomField(input)
		if result != nil || err == nil || *calls != 1 || !body.closed {
			t.Fatalf("invalid create response %q = (%v, %v)", response, result, err)
		}
	}
	for _, status := range []int{302, 307, 409, 503} {
		s, body, calls := fieldCreateFixture("{}", status, strings.NewReader("exact response"))
		result, err := s.CreatePlatformCustomField(input)
		var failure *orders.PlatformHTTPError
		if result != nil || !errors.As(err, &failure) || !errors.Is(err, route4me.InvalidStatusCode) || failure.StatusCode != status ||
			string(failure.Body) != "exact response" || strings.Contains(err.Error(), "exact response") || *calls != 1 || !body.closed {
			t.Fatalf("HTTP %d = (%v, %v)", status, result, err)
		}
	}
	s, body, calls := fieldCreateFixture("{}", 200, io.MultiReader(strings.NewReader("partial"), updatesReadError{}))
	if result, err := s.CreatePlatformCustomField(input); result != nil || !errors.Is(err, io.ErrUnexpectedEOF) || *calls != 1 || !body.closed {
		t.Fatalf("partial response = (%v, %v)", result, err)
	}
	s, _, calls = fieldCreateFixture("", 200, strings.NewReader(""))
	bad := &orders.PlatformCustomFieldCreate{PlatformCustomFieldParams: orders.PlatformCustomFieldParams{TypeInfo: json.RawMessage("{")}}
	for _, invalid := range []*orders.PlatformCustomFieldCreate{nil, bad} {
		if result, err := s.CreatePlatformCustomField(invalid); result != nil || err == nil || *calls != 0 {
			t.Fatal("invalid input reached the transport")
		}
	}
	failure := errors.New("synthetic transport failure")
	s.Client.Client.Transport = exampleTransport(func(r *http.Request) (*http.Response, error) {
		r.Body.Close()
		return nil, failure
	})
	result, err := s.CreatePlatformCustomField(input)
	if result != nil || !errors.Is(err, failure) || strings.Contains(err.Error(), "api_key") {
		t.Fatalf("transport error = (%v, %v)", result, err)
	}
}

func ExampleV5Service_CreatePlatformCustomField() {
	name := "delivery_window"
	s, _, _ := fieldCreateFixture(`{"order_custom_field_name":"delivery_window"}`, 201,
		strings.NewReader(`{"data":{"order_custom_field_uuid":"field-one"}}`))
	field, err := s.CreatePlatformCustomField(&orders.PlatformCustomFieldCreate{Name: &name})
	if err != nil {
		panic(err)
	}
	fmt.Println(field.UUID)
	// Output: field-one
}
