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

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/orders"
)

func ExampleService_Filter() {
	// Filter the existing v4 orders by a scheduled date range. This transport
	// returns synthetic orders in memory and never contacts a provider.
	service := newExampleService(http.MethodPost, url.Values{"limit": {"10"}, "offset": {"0"}},
		`{"filter":{"display":"all","scheduled_for_YYMMDD":["2026-01-01","2026-01-31"]}}`,
		`{"results":[{"order_id":101,"address_alias":"North Delivery","day_scheduled_for_YYMMDD":"2026-01-15"}],"total":1}`)
	limit, offset := uint32(10), uint32(0)
	page, total, err := service.Filter(&orders.FilterQuery{
		Limit:  &limit,
		Offset: &offset,
		Filter: &orders.FilterCriteria{
			Display:      orders.All,
			ScheduledFor: []string{"2026-01-01", "2026-01-31"},
		},
	})
	if err != nil {
		fmt.Println("Filter orders failed:", err)
		return
	}
	fmt.Println("Matching orders:", total)
	for _, order := range page {
		fmt.Printf("%d: %s on %s\n", order.ID, order.AddressAlias, order.DateScheduled)
	}
	// Output:
	// Matching orders: 1
	// 101: North Delivery on 2026-01-15
}

func TestOrderFilterRequest(t *testing.T) {
	limit, offset := uint32(0), uint32(20)
	queryText, start, end := "North & South +/?=", int64(0), int64(9007199254740993)
	query := &orders.FilterQuery{
		Limit:  &limit,
		Offset: &offset,
		Filter: &orders.FilterCriteria{
			Query:                 &queryText,
			Display:               orders.Unrouted,
			ScheduledFor:          []string{"2026-01-01", "2026-01-31"},
			TrackingNumbers:       []string{"TRACK-2", "TRACK-1", "TRACK-2"},
			CreatedTimestampStart: &start,
			CreatedTimestampEnd:   &end,
			Terms:                 map[string]string{"custom_data.delivery_type": "morning & afternoon"},
			Statuses:              []int{0, 2},
		},
	}
	before, err := json.Marshal(query)
	if err != nil {
		t.Fatal(err)
	}
	service := newExampleService(http.MethodPost, url.Values{"limit": {"0"}, "offset": {"20"}},
		`{"filter":{"query":"North & South +/?=","display":"unrouted","scheduled_for_YYMMDD":["2026-01-01","2026-01-31"],"tracking_numbers":["TRACK-2","TRACK-1","TRACK-2"],"created_timestamp_start":0,"created_timestamp_end":9007199254740993,"terms":{"custom_data.delivery_type":"morning & afternoon"},"statuses":[0,2]}}`,
		`{"results":[{"order_id":9007199254740993,"address_alias":"North Delivery","cached_lat":40.7128,"cached_lng":-74.006,"EXT_FIELD_custom_data":{"delivery_type":"morning"}}],"total":25}`)
	page, total, err := service.Filter(query)
	if err != nil || len(page) != 1 || total != 25 {
		t.Fatalf("Filter = %v, %d, %v", page, total, err)
	}
	if page[0].ID != 9007199254740993 || page[0].AddressAlias != "North Delivery" || page[0].CachedLatitude != 40.7128 || page[0].CachedLongitude != -74.006 || page[0].CustomData == nil {
		t.Fatalf("unexpected order: %+v", page[0])
	}
	var customData map[string]string
	if err := json.Unmarshal(*page[0].CustomData, &customData); err != nil || customData["delivery_type"] != "morning" {
		t.Fatalf("custom data = %v, %v", customData, err)
	}
	after, err := json.Marshal(query)
	if err != nil || string(before) != string(after) || limit != 0 || offset != 20 {
		t.Fatal("Filter changed its input")
	}
}

func TestOrderFilterEmptyAndOptional(t *testing.T) {
	for _, response := range []string{
		`{"results":[],"total":0}`,
		`{"results":null,"total":0}`,
	} {
		service := newExampleService(http.MethodPost, nil, `{"filter":{}}`, response)
		page, total, err := service.Filter(&orders.FilterQuery{Filter: &orders.FilterCriteria{}})
		if err != nil || len(page) != 0 || total != 0 {
			t.Fatalf("empty Filter = %v, %d, %v", page, total, err)
		}
	}
	queryText := ""
	service := newExampleService(http.MethodPost, nil, `{"filter":{"query":""}}`, `{"results":[],"total":0}`)
	if _, _, err := service.Filter(&orders.FilterQuery{Filter: &orders.FilterCriteria{Query: &queryText}}); err != nil {
		t.Fatal(err)
	}
}

func TestOrderFilterInvalidInput(t *testing.T) {
	requests := 0
	client := route4me.NewClientWithOptions("example-key", route4me.DefaultTimeout, "https://example.invalid")
	client.Client.Transport = exampleTransport(func(*http.Request) (*http.Response, error) {
		requests++
		return nil, errors.New("unexpected request")
	})
	service := &orders.Service{Client: client}
	for _, query := range []*orders.FilterQuery{nil, {}} {
		page, total, err := service.Filter(query)
		if err == nil || page != nil || total != 0 {
			t.Fatalf("invalid Filter = %v, %d, %v", page, total, err)
		}
	}
	if requests != 0 {
		t.Fatalf("sent %d requests for missing criteria", requests)
	}
}

type orderFilterReadError struct {
	err error
}

func (reader orderFilterReadError) Read([]byte) (int, error) {
	return 0, reader.err
}

func TestOrderFilterErrors(t *testing.T) {
	transportError := errors.New("synthetic transport failure")
	readError := errors.New("synthetic response read failure")
	for _, tc := range []struct {
		name   string
		status int
		body   string
		err    error
	}{
		{name: "transport", err: transportError},
		{name: "read", status: http.StatusOK, err: readError},
		{name: "API", status: http.StatusBadRequest, body: `{"errors":["synthetic filter error"]}`},
		{name: "HTTP", status: http.StatusBadGateway, body: "unavailable"},
		{name: "malformed JSON", status: http.StatusOK, body: "{"},
		{name: "wrong envelope", status: http.StatusOK, body: "[]"},
		{name: "wrong results", status: http.StatusOK, body: `{"results":{},"total":1}`},
		{name: "invalid order", status: http.StatusOK, body: `{"results":[{"order_id":-1}],"total":1}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := route4me.NewClientWithOptions("example-key", route4me.DefaultTimeout, "https://example.invalid")
			requests := 0
			client.Client.Transport = exampleTransport(func(request *http.Request) (*http.Response, error) {
				requests++
				if request.Body != nil {
					defer request.Body.Close()
				}
				wantQuery := url.Values{"api_key": {"example-key"}, "format": {"json"}}
				if request.Method != http.MethodPost || request.URL.Host != "example.invalid" || request.URL.Path != "/api.v4/order.php" || !reflect.DeepEqual(request.URL.Query(), wantQuery) {
					t.Error("unexpected filter request")
				}
				if tc.name == "transport" {
					return nil, tc.err
				}
				body := io.NopCloser(strings.NewReader(tc.body))
				if tc.name == "read" {
					body = io.NopCloser(orderFilterReadError{err: tc.err})
				}
				return &http.Response{StatusCode: tc.status, Body: body, Request: request}, nil
			})
			service := &orders.Service{Client: client}
			page, total, err := service.Filter(&orders.FilterQuery{Filter: &orders.FilterCriteria{Display: orders.All}})
			if err == nil || page != nil || total != 0 || requests != 1 {
				t.Fatalf("Filter = %v, %d, %v; requests = %d", page, total, err, requests)
			}
			if tc.err != nil && !errors.Is(err, tc.err) {
				t.Errorf("error = %v, want %v", err, tc.err)
			}
			if tc.name == "API" && err.Error() != "synthetic filter error" {
				t.Errorf("API error = %v", err)
			}
			if tc.name == "HTTP" && err != route4me.InvalidStatusCode {
				t.Errorf("HTTP error = %v, want InvalidStatusCode", err)
			}
		})
	}
}
