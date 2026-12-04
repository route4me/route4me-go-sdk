package routing_test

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
	"github.com/route4me/route4me-go-sdk/routing"
)

var destinationCustomDataOperations = []struct {
	name string
	call func(*routing.Service, string, int64, map[string]string) (json.RawMessage, error)
}{
	{"wrapped", (*routing.Service).UpdateAddressCustomFields},
	{"raw", (*routing.Service).UpdateAddressCustomData},
}

// The default and custom hosts both terminate at this in-memory transport.
func destinationCustomDataFixture(baseURL, routeID string, destinationID int64, expectedBody, response string, status int) (*routing.Service, *int, *routeStatusBody) {
	const apiKey = "synthetic +&? key"
	client := route4me.NewClient(apiKey)
	if baseURL == "" {
		baseURL = "https://www.route4me.com"
	} else {
		client = route4me.NewClientWithOptions(apiKey, 11*time.Second, baseURL)
	}
	expected, err := url.Parse(baseURL)
	if err != nil {
		panic(err)
	}
	query := url.Values{"api_key": {apiKey}, "format": {"json"}, "route_id": {routeID}, "route_destination_id": {strconv.FormatInt(destinationID, 10)}}
	calls := 0
	body := &routeStatusBody{Reader: strings.NewReader(response)}
	client.Client.Transport = calendarTransport(func(request *http.Request) (*http.Response, error) {
		calls++
		if calls != 1 || request.Method != http.MethodPut || request.URL.Scheme != expected.Scheme || request.URL.Host != expected.Host || request.URL.EscapedPath() != expected.EscapedPath()+"/api.v4/address.php" ||
			!reflect.DeepEqual(request.URL.Query(), query) || request.Header.Get("Content-Type") != "application/json" || request.Body == nil {
			return nil, errors.New("unexpected destination custom-data request")
		}
		defer request.Body.Close()
		data, err := io.ReadAll(request.Body)
		if err != nil || strings.TrimSpace(string(data)) != expectedBody {
			return nil, errors.New("unexpected destination custom-data body")
		}
		return &http.Response{StatusCode: status, Body: body}, nil
	})
	return &routing.Service{Client: client}, &calls, body
}

func TestDestinationCustomDataRequests(t *testing.T) {
	for _, operation := range destinationCustomDataOperations {
		for _, baseURL := range []string{"", "https://api.route4me.com", "https://example.invalid/custom"} {
			for _, tc := range []struct {
				fields map[string]string
				body   string
			}{
				{nil, `{}`},
				{map[string]string{}, `{}`},
				{map[string]string{"door": "north", "empty": "", "custom_fields": "literal field", "route_id": "literal ID", "unicode": "é +&"}, `{"custom_fields":"literal field","door":"north","empty":"","route_id":"literal ID","unicode":"é +\u0026"}`},
			} {
				for _, destinationID := range []int64{0, 9007199254740993, 9223372036854775807, -9223372036854775808} {
					expectedBody := tc.body
					if operation.name == "wrapped" {
						expectedBody = `{"custom_fields":` + expectedBody + `}`
					}
					service, calls, body := destinationCustomDataFixture(baseURL, "route /+?&é", destinationID, expectedBody, `{}`, 200)
					client, transport, timeout := service.Client.Client, service.Client.Client.Transport, service.Client.Client.Timeout
					before, _ := json.Marshal(tc.fields)
					result, err := operation.call(service, "route /+?&é", destinationID, tc.fields)
					if err != nil || string(result) != `{}` || *calls != 1 || !body.closed {
						t.Fatalf("%s request failed: %v", operation.name, err)
					}
					after, _ := json.Marshal(tc.fields)
					if string(before) != string(after) || client != service.Client.Client || client.Timeout != timeout || reflect.ValueOf(client.Transport).Pointer() != reflect.ValueOf(transport).Pointer() {
						t.Fatal("caller fields or configured HTTP client changed")
					}
				}
			}
		}
	}
}

func TestDestinationCustomDataResponses(t *testing.T) {
	for _, operation := range destinationCustomDataOperations {
		for _, response := range []string{
			`{}`,
			`{"route_destination_id":9007199254740993,"custom_fields":{"door":"north","empty":""},"custom_fields_config":[],"custom_fields_str_json":"{}","custom_fields_config_str_json":"[]"}`,
			`{"custom_fields":{},"custom_fields_config":{"door":"string"},"future":{"number":1.2300,"flag":false}}`,
			`{"custom_fields":null,"custom_fields_config":null}`,
		} {
			expectedBody := `{}`
			if operation.name == "wrapped" {
				expectedBody = `{"custom_fields":{}}`
			}
			service, calls, body := destinationCustomDataFixture("", "route", 42, expectedBody, response, 200)
			result, err := operation.call(service, "route", 42, map[string]string{})
			if err != nil || string(result) != response || *calls != 1 || !body.closed {
				t.Fatalf("%s address object changed: %v", operation.name, err)
			}
		}
	}
	// Existing UpdateAddress retains its body IDs and empty-map omission.
	for _, fields := range []map[string]string{nil, {}} {
		service, calls, body := destinationCustomDataFixture("", "route", 42, `{"route_destination_id":42,"route_id":"route"}`, `{"custom_fields":{"door":"north"},"custom_fields_config":[]}`, 200)
		result, err := service.UpdateAddress(&routing.Address{RouteID: "route", RouteDestinationID: json.Number("42"), CustomFields: fields})
		if err != nil || result == nil || result.CustomFields["door"] != "north" || *calls != 1 || !body.closed {
			t.Fatalf("existing UpdateAddress behavior changed: %v", err)
		}
	}
}

func TestDestinationCustomDataErrors(t *testing.T) {
	for _, operation := range destinationCustomDataOperations {
		expectedBody := `{}`
		if operation.name == "wrapped" {
			expectedBody = `{"custom_fields":{}}`
		}
		for _, tc := range []struct {
			response string
			status   int
		}{
			{`{`, 200}, {`null`, 200}, {`[]`, 200}, {`true`, 200}, {`{} {}`, 200},
			{`{}`, 202}, {``, 204}, {`unavailable`, 500}, {`{"errors":["synthetic rejection"]}`, 400},
		} {
			service, calls, body := destinationCustomDataFixture("", "route", 42, expectedBody, tc.response, tc.status)
			result, err := operation.call(service, "route", 42, nil)
			if err == nil || result != nil || *calls != 1 || !body.closed {
				t.Fatalf("%s accepted an invalid response: %v", operation.name, err)
			}
			if tc.status == 400 && err.Error() != "synthetic rejection" || tc.status != 200 && tc.status != 400 && !errors.Is(err, route4me.InvalidStatusCode) {
				t.Fatalf("shared HTTP error changed: %v", err)
			}
		}
		service, calls, body := destinationCustomDataFixture("", "route", 42, expectedBody, `{}`, 200)
		readErr := errors.New("synthetic read failure")
		body.Reader = io.MultiReader(body.Reader, routeExportFailureReader{readErr})
		if result, err := operation.call(service, "route", 42, nil); result != nil || !errors.Is(err, readErr) || *calls != 1 || !body.closed {
			t.Fatal("read failure not preserved")
		}
		transportErr := errors.New("synthetic transport failure")
		transportCalls := 0
		service.Client.Client.Transport = calendarTransport(func(*http.Request) (*http.Response, error) {
			transportCalls++
			return nil, transportErr
		})
		if result, err := operation.call(service, "route", 42, nil); result != nil || !errors.Is(err, transportErr) || transportCalls != 1 {
			t.Fatal("transport failure not preserved")
		}
		if result, err := operation.call(service, "", 42, nil); result != nil || err == nil || transportCalls != 1 {
			t.Fatal("empty route ID sent a request")
		}
	}
}

func TestDestinationCustomDataRedirects(t *testing.T) {
	for _, operation := range destinationCustomDataOperations {
		for _, status := range []int{http.StatusTemporaryRedirect, http.StatusPermanentRedirect} {
			expectedBody := `{}`
			if operation.name == "wrapped" {
				expectedBody = `{"custom_fields":{}}`
			}
			service, calls, body := destinationCustomDataFixture("https://example.invalid/custom", "route", 42, expectedBody, `{}`, status)
			client := service.Client.Client
			transport := client.Transport
			client.Transport = calendarTransport(func(request *http.Request) (*http.Response, error) {
				response, err := transport.RoundTrip(request)
				if response != nil {
					response.Header = http.Header{"Location": {"https://example.invalid/replay"}}
				}
				return response, err
			})
			redirectCalls := 0
			client.CheckRedirect = func(*http.Request, []*http.Request) error {
				redirectCalls++
				return nil
			}
			redirectPolicy := reflect.ValueOf(client.CheckRedirect).Pointer()
			configuredTransport := reflect.ValueOf(client.Transport).Pointer()
			result, err := operation.call(service, "route", 42, nil)
			if result != nil || !errors.Is(err, route4me.InvalidStatusCode) || *calls != 1 || !body.closed || redirectCalls != 0 {
				t.Fatalf("%s status %d replayed a request: %v", operation.name, status, err)
			}
			if service.Client.Client != client || client.Timeout != 11*time.Second || reflect.ValueOf(client.CheckRedirect).Pointer() != redirectPolicy || reflect.ValueOf(client.Transport).Pointer() != configuredTransport {
				t.Fatal("configured client changed")
			}
		}
	}
}

func ExampleService_UpdateAddressCustomFields() {
	service, _ := newOptimizationFixture(http.MethodPut, "/api.v4/address.php", url.Values{"route_id": {"example-route"}, "route_destination_id": {"42"}},
		`{"custom_fields":{"door":"north"}}`, `{"route_destination_id":42,"custom_fields":{"door":"north"},"custom_fields_config":{"door":"string"}}`)
	result, err := service.UpdateAddressCustomFields("example-route", 42, map[string]string{"door": "north"})
	if err != nil {
		panic(err)
	}
	fmt.Println(string(result))
	// Output: {"route_destination_id":42,"custom_fields":{"door":"north"},"custom_fields_config":{"door":"string"}}
}

func ExampleService_UpdateAddressCustomData() {
	service, _ := newOptimizationFixture(http.MethodPut, "/api.v4/address.php", url.Values{"route_id": {"example-route"}, "route_destination_id": {"42"}},
		`{"door":"north"}`, `{"route_destination_id":42,"custom_fields":{"door":"north"},"custom_fields_config":[]}`)
	result, err := service.UpdateAddressCustomData("example-route", 42, map[string]string{"door": "north"})
	if err != nil {
		panic(err)
	}
	fmt.Println(string(result))
	// Output: {"route_destination_id":42,"custom_fields":{"door":"north"},"custom_fields_config":[]}
}
