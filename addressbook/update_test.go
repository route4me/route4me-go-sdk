package addressbook_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/addressbook"
)

type v5UpdateResponseBody struct {
	io.Reader
	closed bool
}

func (body *v5UpdateResponseBody) Close() error {
	body.closed = true
	return nil
}

// v5UpdateFixture handles exactly one synthetic request. It never delegates to
// a network transport, even when a request or response is unexpected.
func v5UpdateFixture(id int64, wantBody string, status int, response string) (*addressbook.V5Service, *int, *v5UpdateResponseBody) {
	return v5ContactWriteFixture(http.MethodPut, strconv.FormatInt(id, 10), wantBody, status, response)
}

func v5ContactWriteFixture(method, suffix, wantBody string, status int, response string) (*addressbook.V5Service, *int, *v5UpdateResponseBody) {
	service := addressbook.NewV5ServiceWithOptions("example-key", 3*time.Second, "https://example.invalid/modules")
	calls := 0
	responseBody := &v5UpdateResponseBody{Reader: strings.NewReader(response)}
	service.Client.Client.Transport = v5DeletionTransport(func(request *http.Request) (*http.Response, error) {
		calls++
		if calls != 1 || request.Method != method || request.URL.Scheme != "https" ||
			request.URL.Host != "example.invalid" ||
			request.URL.EscapedPath() != "/modules/api/v5.0/address-book/addresses/"+suffix ||
			!reflect.DeepEqual(request.URL.Query(), url.Values{"api_key": {"example-key"}, "format": {"json"}}) ||
			request.Header.Get("Content-Type") != "application/json" || request.Body == nil {
			return nil, errors.New("unexpected v5 contact update request")
		}
		defer request.Body.Close()
		body, err := io.ReadAll(request.Body)
		if err != nil || strings.TrimSpace(string(body)) != wantBody || request.ContentLength != int64(len(body)) {
			return nil, errors.New("unexpected v5 contact update body")
		}
		return &http.Response{StatusCode: status, Body: responseBody}, nil
	})
	return service, &calls, responseBody
}

func TestV5AddressBookUpdateRequest(t *testing.T) {
	fields := addressbook.V5ContactFields{
		"address_1":           json.RawMessage(`"101 Example Street"`),
		"address_2":           json.RawMessage(`""`),
		"cached_lat":          json.RawMessage(`0`),
		"cached_lng":          json.RawMessage(`-74.1234567890123456789`),
		"curbside_lat":        json.RawMessage(`null`),
		"curbside_lng":        nil,
		"eligible_depot":      json.RawMessage(`false`),
		"schedule":            json.RawMessage(`[]`),
		"address_custom_data": json.RawMessage(`{"reference":9007199254740993,"options":{},"text":"synthetic"}`),
	}
	before, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"address_1":"101 Example Street","address_2":"","address_custom_data":{"reference":9007199254740993,"options":{},"text":"synthetic"},"cached_lat":0,"cached_lng":-74.1234567890123456789,"curbside_lat":null,"curbside_lng":null,"eligible_depot":false,"schedule":[]}`
	service, calls, body := v5UpdateFixture(9007199254740993, want, 200, `{"address_id":9007199254740993}`)
	client := service.Client.Client
	result, err := service.UpdateByID(9007199254740993, fields)
	if err != nil || string(result["address_id"]) != "9007199254740993" || *calls != 1 || !body.closed {
		t.Fatalf("update = (%v, %v), calls=%d, closed=%v", result, err, *calls, body.closed)
	}
	if service.Client.Client != client || client.Timeout != 3*time.Second {
		t.Fatal("configured HTTP client changed")
	}
	after, err := json.Marshal(fields)
	if err != nil || string(before) != string(after) || fields["curbside_lng"] != nil {
		t.Fatal("input fields changed")
	}
	if _, present := fields["address_alias"]; present {
		t.Fatal("an omitted field was added")
	}
}

func TestV5AddressBookUpdateResponse(t *testing.T) {
	response := `{"address_id":9007199254740993,"member_id":9007199254740995,"created_timestamp":"1700000000","cached_lat":40.1234567890123456789,"address_2":null,"schedule":[],"address_custom_data":{"count":9007199254740997,"enabled":false},"future_field":{"values":[1,null,"x"]}}`
	service, _, body := v5UpdateFixture(17, `{"address_alias":"Updated"}`, 200, response)
	fields := addressbook.V5ContactFields{"address_alias": json.RawMessage(`"Updated"`)}
	result, err := service.UpdateByID(17, fields)
	if err != nil || !body.closed {
		t.Fatalf("response = (%v, %v), closed=%v", result, err, body.closed)
	}
	for key, want := range map[string]string{
		"address_id":          "9007199254740993",
		"member_id":           "9007199254740995",
		"created_timestamp":   `"1700000000"`,
		"cached_lat":          "40.1234567890123456789",
		"address_2":           "null",
		"schedule":            "[]",
		"address_custom_data": `{"count":9007199254740997,"enabled":false}`,
		"future_field":        `{"values":[1,null,"x"]}`,
	} {
		if string(result[key]) != want {
			t.Errorf("field %s = %s, want %s", key, result[key], want)
		}
	}
	if _, present := result["address_alias"]; present {
		t.Fatal("response was filled with request fields")
	}
	service, _, _ = v5UpdateFixture(17, `{"address_alias":"Updated"}`, 200, `{}`)
	result, err = service.UpdateByID(17, fields)
	if err != nil || result == nil || len(result) != 0 {
		t.Fatalf("empty object = (%v, %v)", result, err)
	}
}

func TestV5AddressBookUpdateErrors(t *testing.T) {
	fields := addressbook.V5ContactFields{"address_alias": json.RawMessage(`"Updated"`)}
	for _, status := range []int{201, 202, 204, 404, 406, 500} {
		t.Run(strconv.Itoa(status), func(t *testing.T) {
			response := `{"errors":["synthetic rejection"]}`
			service, _, body := v5UpdateFixture(17, `{"address_alias":"Updated"}`, status, response)
			result, err := service.UpdateByID(17, fields)
			var httpError *addressbook.HTTPError
			if result != nil || !errors.As(err, &httpError) || !errors.Is(err, route4me.InvalidStatusCode) ||
				httpError.StatusCode != status || string(httpError.Body) != response || !body.closed {
				t.Fatalf("HTTP error = (%v, %v), closed=%v", result, err, body.closed)
			}
			if strings.Contains(err.Error(), "synthetic rejection") {
				t.Fatal("HTTP error string contains response data")
			}
		})
	}
	for _, response := range []string{"", "{", `{} {}`, `[]`, `17`, `"text"`, `null`} {
		service, _, body := v5UpdateFixture(17, `{"address_alias":"Updated"}`, 200, response)
		if result, err := service.UpdateByID(17, fields); result != nil || err == nil || !body.closed {
			t.Fatalf("invalid response = (%v, %v), closed=%v", result, err, body.closed)
		}
	}
	for _, status := range []int{200, 406} {
		service, _, body := v5UpdateFixture(17, `{"address_alias":"Updated"}`, status, "")
		body.Reader = io.MultiReader(strings.NewReader(`{"address_id":17}`), v5DeletionBrokenBody{})
		if result, err := service.UpdateByID(17, fields); result != nil || !errors.Is(err, io.ErrUnexpectedEOF) || !body.closed {
			t.Fatalf("read failure = (%v, %v), closed=%v", result, err, body.closed)
		}
	}
	service := addressbook.NewV5Service("example-key")
	failure := errors.New("synthetic transport failure")
	service.Client.Client.Transport = v5DeletionTransport(func(*http.Request) (*http.Response, error) {
		return nil, failure
	})
	if result, err := service.UpdateByID(17, fields); result != nil || !errors.Is(err, failure) {
		t.Fatalf("transport failure = (%v, %v)", result, err)
	}
}

func TestV5AddressBookUpdateInvalidInput(t *testing.T) {
	service := addressbook.NewV5Service("example-key")
	calls := 0
	service.Client.Client.Transport = v5DeletionTransport(func(*http.Request) (*http.Response, error) {
		calls++
		return nil, errors.New("unexpected request")
	})
	for _, fields := range []addressbook.V5ContactFields{nil, {}, {"address_alias": json.RawMessage(`{`)}} {
		if result, err := service.UpdateByID(17, fields); result != nil || err == nil {
			t.Fatal("empty or malformed input was accepted")
		}
	}
	if calls != 0 {
		t.Fatalf("invalid input made %d requests", calls)
	}
}

func ExampleV5Service_UpdateByID() {
	// A synthetic transport supplies the response without contacting a provider.
	// In an application, initialize addressbook.NewV5Service with your API key.
	service, _, _ := v5UpdateFixture(101,
		`{"address_1":"101 Example Street","address_2":"","address_alias":"North Depot Receiving","cached_lat":40.7128,"cached_lng":-74.006}`,
		200, `{"address_id":101,"address_alias":"North Depot Receiving","address_2":""}`)
	contact, err := service.UpdateByID(101, addressbook.V5ContactFields{
		"address_1":     json.RawMessage(`"101 Example Street"`),
		"address_2":     json.RawMessage(`""`), // Explicit empty string; other optional fields are omitted.
		"address_alias": json.RawMessage(`"North Depot Receiving"`),
		"cached_lat":    json.RawMessage(`40.7128`),
		"cached_lng":    json.RawMessage(`-74.006`),
	})
	if err != nil {
		fmt.Println("Update contact failed:", err)
		return
	}
	var alias string
	if err := json.Unmarshal(contact["address_alias"], &alias); err != nil {
		fmt.Println("Read contact alias failed:", err)
		return
	}
	fmt.Printf("Updated %s: %s\n", contact["address_id"], alias)
	// Output: Updated 101: North Depot Receiving
}
