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

type historyFixture struct {
	host     string
	query    url.Values
	response string
	status   int
	err      error
	body     io.ReadCloser
	calls    int
}

// This fixture validates the whole request and never delegates to a network.
func (fixture *historyFixture) RoundTrip(request *http.Request) (*http.Response, error) {
	fixture.calls++
	if request.Body != nil {
		defer request.Body.Close()
		body, err := io.ReadAll(request.Body)
		if err != nil || len(body) != 0 {
			return nil, errors.New("unexpected order-history body")
		}
	}
	wantQuery := url.Values{"api_key": {"example-key"}, "format": {"json"}}
	for key, values := range fixture.query {
		wantQuery[key] = values
	}
	if fixture.calls != 1 || request.Method != http.MethodGet || request.URL.Scheme != "https" || request.URL.Host != fixture.host ||
		request.URL.EscapedPath() != "/modules/api/v5.0/orders/history" || request.Header.Get("Content-Type") != "" ||
		request.ContentLength != 0 || !reflect.DeepEqual(request.URL.Query(), wantQuery) {
		return nil, errors.New("unexpected order-history request")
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

func historyService(query url.Values, response string) (*orders.V5Service, *historyFixture) {
	service := orders.NewV5ServiceWithOptions("example-key", 3*time.Second, "https://example.invalid/modules")
	fixture := &historyFixture{host: "example.invalid", query: query, response: response, status: http.StatusOK}
	service.Client.Client.Transport = fixture
	return service, fixture
}

func ExampleV5Service_GetHistory() {
	// This fixture replaces the transport with a synthetic response. No provider
	// request or automatic cursor follow-up occurs.
	service, _ := historyService(url.Values{"order_id": {"101"}},
		`{"next_page_cursor":"opaque-next","results":[{"created_timestamp":1767225600,"order_id":101,"event_type":1,"order_diffs":[{"field":"address_alias","old_value":"Old","new_value":"New"}],"order_model":{"order_id":101}}]}`)
	id := int64(101)
	page, err := service.GetHistory(&orders.HistoryQuery{OrderID: &id})
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, entry := range page.Results {
		fmt.Println(entry.OrderID, entry.CreatedTimestamp)
	}
	if page.NextPageCursor != nil {
		fmt.Println("Returned cursor:", *page.NextPageCursor)
	}
	// Output:
	// 101 1767225600
	// Returned cursor: opaque-next
}

func TestOrderHistoryConstructors(t *testing.T) {
	service := orders.NewV5Service("example-key")
	if service.Client.APIKey != "example-key" || service.Client.BaseURL != "https://wh.route4me.com/modules" || service.Client.Client.Timeout != route4me.DefaultTimeout {
		t.Fatal("unexpected v5 orders service defaults")
	}
	fixture := &historyFixture{host: "wh.route4me.com", status: http.StatusOK, response: `{"results":[]}`}
	service.Client.Client.Transport = fixture
	if _, err := service.GetHistory(nil); err != nil || fixture.calls != 1 {
		t.Fatalf("canonical v5 host request failed: %v", err)
	}
	if orders.NewService("example-key").Client.BaseURL != "https://api.route4me.com" {
		t.Fatal("v4 service default changed")
	}
}

func TestOrderHistoryQuery(t *testing.T) {
	zero, large, tracking, empty := int64(0), int64(9223372036854775807), "TRACK +/?=&", ""
	for _, tc := range []struct {
		name  string
		query *orders.HistoryQuery
		want  url.Values
	}{
		{"nil", nil, nil},
		{"empty", &orders.HistoryQuery{}, nil},
		{"zero", &orders.HistoryQuery{OrderID: &zero}, url.Values{"order_id": {"0"}}},
		{"large ID", &orders.HistoryQuery{OrderID: &large}, url.Values{"order_id": {"9223372036854775807"}}},
		{"tracking", &orders.HistoryQuery{TrackingNumber: &tracking}, url.Values{"tracking_number": {"TRACK +/?=&"}}},
		{"both", &orders.HistoryQuery{OrderID: &large, TrackingNumber: &empty}, url.Values{"order_id": {"9223372036854775807"}, "tracking_number": {""}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service, fixture := historyService(tc.want, `{"results":[]}`)
			client := service.Client.Client
			before, err := json.Marshal(tc.query)
			if err != nil {
				t.Fatal(err)
			}
			page, err := service.GetHistory(tc.query)
			if err != nil || page == nil || page.Results == nil || len(page.Results) != 0 || fixture.calls != 1 {
				t.Fatalf("history = %+v, %v; calls = %d", page, err, fixture.calls)
			}
			after, err := json.Marshal(tc.query)
			if err != nil || string(before) != string(after) || service.Client.Client != client || client.Transport != fixture || client.Timeout != 3*time.Second {
				t.Fatal("query, client, transport or timeout changed")
			}
		})
	}
}

func TestOrderHistoryResponse(t *testing.T) {
	service, fixture := historyService(nil,
		`{"next_page_cursor":"opaque +/=?&","results":[{"created_timestamp":9007199254740993,"order_id":"9223372036854775807","event_type":0,"member_id":9007199254740993,"root_member_id":null,"order_diffs":[{"field":"count","old_value":null,"new_value":9007199254740993}],"order_model":{"order_id":9223372036854775807,"pending":false}},{"created_timestamp":"1767225600","order_id":101,"event_type":2,"member_id":null,"root_member_id":17,"order_diffs":"[{\"field\":\"name\",\"old_value\":\"Old\",\"new_value\":\"New\"}]","order_model":"{\"order_id\":101}"},{"order_diffs":null},{}]}`)
	page, err := service.GetHistory(nil)
	if err != nil || page == nil || page.NextPageCursor == nil || *page.NextPageCursor != "opaque +/=?&" || fixture.calls != 1 {
		t.Fatalf("history = %+v, %v; calls = %d", page, err, fixture.calls)
	}
	want := []orders.HistoryEntry{
		{CreatedTimestamp: "9007199254740993", OrderID: "9223372036854775807", EventType: "0", MemberID: "9007199254740993", OrderDiffs: json.RawMessage(`[{"field":"count","old_value":null,"new_value":9007199254740993}]`), OrderModel: json.RawMessage(`{"order_id":9223372036854775807,"pending":false}`)},
		{CreatedTimestamp: "1767225600", OrderID: "101", EventType: "2", RootMemberID: "17", OrderDiffs: json.RawMessage(`"[{\"field\":\"name\",\"old_value\":\"Old\",\"new_value\":\"New\"}]"`), OrderModel: json.RawMessage(`"{\"order_id\":101}"`)},
		{OrderDiffs: json.RawMessage(`null`)},
		{},
	}
	if !reflect.DeepEqual(page.Results, want) {
		t.Fatalf("history IDs, raw fields or order changed: %+v", page.Results)
	}
	for _, tc := range []struct {
		response    string
		emptyArray  bool
		emptyCursor bool
	}{
		{`{"results":[],"next_page_cursor":""}`, true, true},
		{`{"results":null,"next_page_cursor":null}`, false, false},
		{`{}`, false, false},
	} {
		service, _ := historyService(nil, tc.response)
		page, err := service.GetHistory(nil)
		if err != nil || page == nil || len(page.Results) != 0 || (page.Results != nil) != tc.emptyArray || (page.NextPageCursor != nil) != tc.emptyCursor {
			t.Fatalf("response %s = %+v, %v", tc.response, page, err)
		}
	}
}

func TestOrderHistoryErrors(t *testing.T) {
	failure := errors.New("synthetic order-history failure")
	for _, tc := range []struct {
		name     string
		status   int
		response string
		want     error
		message  string
	}{
		{"transport", 0, "", failure, ""},
		{"read", 200, "partial", io.ErrUnexpectedEOF, ""},
		{"HTTP", 503, "unavailable", route4me.InvalidStatusCode, ""},
		{"no content", 204, "", route4me.InvalidStatusCode, ""},
		{"API", 400, `{"errors":["synthetic rejection"]}`, nil, "synthetic rejection"},
		{"syntax", 200, `{`, nil, ""},
		{"results type", 200, `{"results":{}}`, nil, ""},
		{"cursor type", 200, `{"next_page_cursor":17}`, nil, ""},
		{"invalid ID", 200, `{"results":[{"order_id":"invalid"}]}`, nil, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service, fixture := historyService(nil, tc.response)
			fixture.status = tc.status
			body := &updatesBody{Reader: strings.NewReader(tc.response)}
			fixture.body = body
			if tc.name == "transport" {
				fixture.err = failure
			}
			if tc.name == "read" {
				body.Reader = io.MultiReader(body.Reader, updatesReadError{})
			}
			page, err := service.GetHistory(nil)
			if page != nil || err == nil || fixture.calls != 1 || (tc.want != nil && !errors.Is(err, tc.want)) || (tc.message != "" && err.Error() != tc.message) {
				t.Fatalf("history = %+v, %v; calls = %d", page, err, fixture.calls)
			}
			if tc.name != "transport" && !body.closed {
				t.Fatal("response body was not closed")
			}
		})
	}
}
