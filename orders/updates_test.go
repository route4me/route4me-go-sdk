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

type updatesFixture struct {
	host     string
	query    url.Values
	response string
	status   int
	err      error
	body     io.ReadCloser
	calls    int
}

// The fixture validates requests in memory and never delegates to a provider.
func (fixture *updatesFixture) RoundTrip(request *http.Request) (*http.Response, error) {
	fixture.calls++
	if request.Body != nil {
		defer request.Body.Close()
		body, err := io.ReadAll(request.Body)
		if err != nil || len(body) != 0 {
			return nil, errors.New("unexpected updates request body")
		}
	}
	wantQuery := url.Values{"api_key": {"example-key"}, "format": {"json"}}
	for key, values := range fixture.query {
		wantQuery[key] = values
	}
	if fixture.calls != 1 || request.Method != http.MethodGet || request.URL.Scheme != "https" ||
		request.URL.Host != fixture.host || request.URL.EscapedPath() != "/api.v4/orders/changes.php" ||
		request.Header.Get("Content-Type") != "" || request.ContentLength != 0 || !reflect.DeepEqual(request.URL.Query(), wantQuery) {
		return nil, errors.New("unexpected updates request")
	}
	if fixture.err != nil {
		return nil, fixture.err
	}
	body := fixture.body
	if body == nil {
		body = io.NopCloser(strings.NewReader(fixture.response))
	}
	return &http.Response{StatusCode: fixture.status, Body: body, Request: request}, nil
}

func updatesService(query url.Values, response string) (*orders.Service, *updatesFixture) {
	service := orders.NewServiceWithOptions("example-key", 3*time.Second, "https://example.invalid")
	fixture := &updatesFixture{host: "example.invalid", query: query, response: response, status: http.StatusOK}
	service.Client.Client.Transport = fixture
	return service, fixture
}

func ExampleService_GetUpdates() {
	// The fixture uses the public constructor and replaces its transport with
	// synthetic data. No provider request or automatic polling occurs.
	service, _ := updatesService(url.Values{"last_known_ts": {"1767225600"}},
		`{"data":[{"order_id":101,"updated_timestamp":"1767225601","EXT_FIELD_custom_data":{"delivery_status":"delivered"}}]}`)
	lastKnown := int64(1767225600)
	changes, err := service.GetUpdates(&orders.UpdatesQuery{LastKnownTimestamp: &lastKnown})
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, change := range changes {
		// UpdatedTimestamp is JSON, preserving the API's quoted representation.
		fmt.Printf("%s %s\n", change.OrderID, change.UpdatedTimestamp)
	}
	// Output: 101 "1767225601"
}

func TestOrderUpdatesConstructors(t *testing.T) {
	service := orders.NewService("example-key")
	if service.Client.APIKey != "example-key" || service.Client.BaseURL != "https://api.route4me.com" || service.Client.Client.Timeout != route4me.DefaultTimeout {
		t.Fatal("unexpected default orders service settings")
	}
	// Even this default-host check replaces the transport before making a call.
	fixture := &updatesFixture{host: "api.route4me.com", status: http.StatusOK, response: `{"data":[]}`}
	service.Client.Client.Transport = fixture
	if _, err := service.GetUpdates(nil); err != nil || fixture.calls != 1 {
		t.Fatalf("canonical host request failed: %v", err)
	}
}

func TestOrderUpdatesQuery(t *testing.T) {
	zero, large, negative := int64(0), int64(9223372036854775807), int64(-1)
	for _, tc := range []struct {
		name  string
		query *orders.UpdatesQuery
		want  url.Values
	}{
		{"nil", nil, nil},
		{"empty", &orders.UpdatesQuery{}, nil},
		{"zero", &orders.UpdatesQuery{LastKnownTimestamp: &zero}, url.Values{"last_known_ts": {"0"}}},
		{"large", &orders.UpdatesQuery{LastKnownTimestamp: &large}, url.Values{"last_known_ts": {"9223372036854775807"}}},
		{"signed", &orders.UpdatesQuery{LastKnownTimestamp: &negative}, url.Values{"last_known_ts": {"-1"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service, fixture := updatesService(tc.want, `{"data":[]}`)
			client := service.Client.Client
			before, err := json.Marshal(tc.query)
			if err != nil {
				t.Fatal(err)
			}
			changes, err := service.GetUpdates(tc.query)
			if err != nil || changes == nil || len(changes) != 0 || fixture.calls != 1 {
				t.Fatalf("updates = %v, %v; calls = %d", changes, err, fixture.calls)
			}
			after, err := json.Marshal(tc.query)
			if err != nil || string(before) != string(after) || service.Client.Client != client || client.Transport != fixture || client.Timeout != 3*time.Second {
				t.Fatal("query, configured client, transport or timeout changed")
			}
		})
	}
}

func TestOrderUpdatesResponse(t *testing.T) {
	service, fixture := updatesService(nil,
		`{"data":[{"order_id":9007199254740993,"updated_timestamp":"1767225601","EXT_FIELD_custom_data":{"status":"delivered"}},{"order_id":"9223372036854775807","updated_timestamp":9007199254740993,"EXT_FIELD_custom_data":{"number":9007199254740993,"empty":null}},{"order_id":null,"updated_timestamp":null,"EXT_FIELD_custom_data":[]},{}],"future_metadata":true}`)
	changes, err := service.GetUpdates(nil)
	if err != nil || len(changes) != 4 || fixture.calls != 1 {
		t.Fatalf("updates = %+v, %v; calls = %d", changes, err, fixture.calls)
	}
	want := []orders.OrderUpdate{
		{OrderID: "9007199254740993", UpdatedTimestamp: json.RawMessage(`"1767225601"`), CustomData: json.RawMessage(`{"status":"delivered"}`)},
		{OrderID: "9223372036854775807", UpdatedTimestamp: json.RawMessage(`9007199254740993`), CustomData: json.RawMessage(`{"number":9007199254740993,"empty":null}`)},
		{UpdatedTimestamp: json.RawMessage(`null`), CustomData: json.RawMessage(`[]`)},
		{},
	}
	if !reflect.DeepEqual(changes, want) {
		t.Fatalf("raw values, IDs or order changed: %+v", changes)
	}
	for _, response := range []string{`{"data":null}`, `{}`, `null`} {
		service, _ := updatesService(nil, response)
		if changes, err := service.GetUpdates(nil); changes != nil || err != nil {
			t.Fatalf("response %s = %+v, %v", response, changes, err)
		}
	}
}

type updatesBody struct {
	io.Reader
	closed bool
}

func (body *updatesBody) Close() error { body.closed = true; return nil }

type updatesReadError struct{}

func (updatesReadError) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestOrderUpdatesErrors(t *testing.T) {
	failure := errors.New("synthetic updates transport failure")
	for _, tc := range []struct {
		name     string
		status   int
		response string
		want     error
		message  string
	}{
		{"transport", 0, "", failure, ""},
		{"read", 200, "partial", io.ErrUnexpectedEOF, ""},
		{"status", 503, "unavailable", route4me.InvalidStatusCode, ""},
		{"no content", 204, "", route4me.InvalidStatusCode, ""},
		{"API", 400, `{"errors":["synthetic rejection"]}`, nil, "synthetic rejection"},
		{"syntax", 200, `{`, nil, ""},
		{"wrong data", 200, `{"data":{}}`, nil, ""},
		{"invalid ID", 200, `{"data":[{"order_id":"invalid"}]}`, nil, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service, fixture := updatesService(nil, tc.response)
			fixture.status = tc.status
			body := &updatesBody{Reader: strings.NewReader(tc.response)}
			fixture.body = body
			if tc.name == "transport" {
				fixture.err = failure
			}
			if tc.name == "read" {
				body.Reader = io.MultiReader(body.Reader, updatesReadError{})
			}
			changes, err := service.GetUpdates(nil)
			if changes != nil || err == nil || fixture.calls != 1 || (tc.want != nil && !errors.Is(err, tc.want)) || (tc.message != "" && err.Error() != tc.message) {
				t.Fatalf("updates = %+v, %v; calls = %d", changes, err, fixture.calls)
			}
			if tc.name != "transport" && !body.closed {
				t.Fatal("response body was not closed")
			}
		})
	}
}
