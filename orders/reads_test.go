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

// orderReadFixture validates one complete POST and supplies synthetic data.
// It never delegates to a network transport, even for the published host.
func orderReadFixture(baseURL, path, wantBody string, query url.Values, status int, response string) (*orders.V5Service, *updatesBody, *int) {
	var service *orders.V5Service
	if baseURL == "" {
		service = orders.NewV5Service("example-key")
		baseURL = orders.V5BaseURL
	} else {
		service = orders.NewV5ServiceWithOptions("example-key", 3*time.Second, baseURL)
	}
	wantURL, err := url.Parse(baseURL + path)
	if err != nil {
		panic(err)
	}
	wantQuery := url.Values{"api_key": {"example-key"}, "format": {"json"}}
	for key, values := range query {
		wantQuery[key] = values
	}
	body := &updatesBody{Reader: strings.NewReader(response)}
	calls := 0
	service.Client.Client.Transport = exampleTransport(func(request *http.Request) (*http.Response, error) {
		calls++
		if calls != 1 || request.Method != http.MethodPost || request.URL.Scheme != wantURL.Scheme || request.URL.Host != wantURL.Host ||
			request.URL.EscapedPath() != wantURL.EscapedPath() || !reflect.DeepEqual(request.URL.Query(), wantQuery) ||
			request.Header.Get("Content-Type") != "application/json" || request.Body == nil {
			return nil, errors.New("unexpected order-read request")
		}
		defer request.Body.Close()
		sent, err := io.ReadAll(request.Body)
		if err != nil || strings.TrimSpace(string(sent)) != wantBody || request.ContentLength != int64(len(sent)) {
			return nil, errors.New("unexpected order-read JSON body")
		}
		return &http.Response{StatusCode: status, Body: body}, nil
	})
	return service, body, &calls
}

func TestOrderReadsPlatformSearch(t *testing.T) {
	fields := orders.PlatformSearchFields{
		"offset": json.RawMessage(`0`), "limit": json.RawMessage(`9007199254740993`),
		"fields":                        json.RawMessage(`["order_uuid","member_id","order_uuid"]`),
		"return_provided_fields_as_map": json.RawMessage(`false`),
		"search":                        json.RawMessage(`{"query":"North & South","matches":{"custom_data":{"reference":9007199254740995}}}`),
		"filters":                       json.RawMessage(`{"only_geocoded":false,"day_added":{"start":"2026-01-01","end":"2026-01-31"},"excluded_ids":[]}`),
	}
	wantBody := `{"fields":["order_uuid","member_id","order_uuid"],"filters":{"only_geocoded":false,"day_added":{"start":"2026-01-01","end":"2026-01-31"},"excluded_ids":[]},"limit":9007199254740993,"offset":0,"return_provided_fields_as_map":false,"search":{"query":"North \u0026 South","matches":{"custom_data":{"reference":9007199254740995}}}}`
	response := `{"results":[{"order_uuid":"order-one","member_id":9007199254740993,"custom_data":{"enabled":false}},["order-two",9007199254740995,null]],"fields":["order_uuid","member_id","custom_data"],"total":9007199254740997}`
	before, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	for _, baseURL := range []string{"", "https://example.invalid/custom/modules"} {
		service, body, calls := orderReadFixture(baseURL, "/api/v5.0/orders-platform", wantBody, nil, 200, response)
		client := service.Client.Client
		page, err := service.SearchPlatformOrders(fields, nil)
		if err != nil || page == nil || len(page.Results) != 2 || page.Total == nil || page.Total.String() != "9007199254740997" ||
			string(page.Results[0]) != `{"order_uuid":"order-one","member_id":9007199254740993,"custom_data":{"enabled":false}}` ||
			string(page.Results[1]) != `["order-two",9007199254740995,null]` || !reflect.DeepEqual(page.Fields, []string{"order_uuid", "member_id", "custom_data"}) || *calls != 1 || !body.closed {
			t.Fatalf("platform search = (%v, %v)", page, err)
		}
		after, err := json.Marshal(fields)
		wantTimeout := 3 * time.Second
		if baseURL == "" {
			wantTimeout = route4me.DefaultTimeout
		}
		if err != nil || string(before) != string(after) || service.Client.Client != client || client.Timeout != wantTimeout {
			t.Fatal("search changed its input or configured client")
		}
	}
	for _, key := range []string{"", "example-org +&/"} {
		service, body, calls := orderReadFixture("https://example.invalid/modules", "/api/v5.0/orders-platform", `{}`, url.Values{"organization_api_key": {key}}, 200, `{"results":[],"total":0}`)
		options := &orders.PlatformSearchOptions{OrganizationAPIKey: &key}
		page, err := service.SearchPlatformOrders(orders.PlatformSearchFields{}, options)
		if err != nil || page == nil || page.Results == nil || page.Total == nil || page.Total.String() != "0" || *options.OrganizationAPIKey != key || *calls != 1 || !body.closed {
			t.Fatalf("search query option = (%v, %v)", page, err)
		}
	}
	for _, tc := range []struct {
		fields orders.PlatformSearchFields
		body   string
	}{
		{orders.PlatformSearchFields{"order_by": json.RawMessage(`["-day_added"]`), "return_provided_fields_as_map": json.RawMessage(`"true"`)}, `{"order_by":["-day_added"],"return_provided_fields_as_map":"true"}`},
		{orders.PlatformSearchFields{"orderBy": json.RawMessage(`["day_added","desc"]`), "return_provided_fields_as_map": json.RawMessage(`true`)}, `{"orderBy":["day_added","desc"],"return_provided_fields_as_map":true}`},
		{orders.PlatformSearchFields{"filters": json.RawMessage(`null`)}, `{"filters":null}`},
	} {
		service, body, calls := orderReadFixture("https://example.invalid/modules", "/api/v5.0/orders-platform", tc.body, nil, 200, `{}`)
		if page, err := service.SearchPlatformOrders(tc.fields, &orders.PlatformSearchOptions{}); err != nil || page == nil || *calls != 1 || !body.closed {
			t.Fatalf("raw search representation = (%v, %v)", page, err)
		}
	}
}

func TestOrderReadsArchive(t *testing.T) {
	empty, cursor := "", "opaque/+& cursor"
	zero, size := int64(0), int64(9007199254740993)
	emptyDates, dates := []string{}, []string{"2026-01-31", "2026-01-01", "2026-01-31"}
	for _, tc := range []struct {
		query *orders.ArchiveQuery
		body  string
	}{
		{nil, `{}`},
		{&orders.ArchiveQuery{}, `{}`},
		{&orders.ArchiveQuery{Cursor: &empty, PerPage: &zero, Filters: &orders.ArchiveFilters{}}, `{"cursor":"","per_page":0,"filters":{}}`},
		{&orders.ArchiveQuery{Filters: &orders.ArchiveFilters{DayAdded: &emptyDates}}, `{"filters":{"day_added":[]}}`},
		{&orders.ArchiveQuery{Cursor: &cursor, PerPage: &size, Filters: &orders.ArchiveFilters{DayAdded: &dates}}, `{"cursor":"opaque/+\u0026 cursor","per_page":9007199254740993,"filters":{"day_added":["2026-01-31","2026-01-01","2026-01-31"]}}`},
	} {
		before, err := json.Marshal(tc.query)
		if err != nil {
			t.Fatal(err)
		}
		service, body, calls := orderReadFixture("https://example.invalid/modules", "/api/v5.0/orders/archive", tc.body, nil, 200,
			`{"next_page_cursor":"next opaque cursor","items":[{"order_id":9007199254740993,"created_timestamp":9223372036854775807,"member_id":null,"is_completed":false},{"order_id":9007199254740995,"EXT_FIELD_custom":"value"}]}`)
		page, err := service.GetArchivedOrders(tc.query)
		if err != nil || page == nil || page.NextPageCursor == nil || *page.NextPageCursor != "next opaque cursor" || len(page.Items) != 2 ||
			string(page.Items[0]) != `{"order_id":9007199254740993,"created_timestamp":9223372036854775807,"member_id":null,"is_completed":false}` || *calls != 1 || !body.closed {
			t.Fatalf("archive listing = (%v, %v)", page, err)
		}
		after, err := json.Marshal(tc.query)
		if err != nil || string(before) != string(after) {
			t.Fatal("archive listing changed query values")
		}
	}
}

func TestOrderReadsGroups(t *testing.T) {
	for _, tc := range []struct {
		query *orders.GroupQuery
		body  string
	}{
		{&orders.GroupQuery{}, `{"filters":{"scheduled_for_range":[],"statuses":[]}}`},
		{&orders.GroupQuery{ScheduledForRange: []string{}, Statuses: []int64{}}, `{"filters":{"scheduled_for_range":[],"statuses":[]}}`},
		{&orders.GroupQuery{ScheduledForRange: []string{"2026-01-31", "2026-01-01", "2026-01-31"}, Statuses: []int64{0, 18, 0}}, `{"filters":{"scheduled_for_range":["2026-01-31","2026-01-01","2026-01-31"],"statuses":[0,18,0]}}`},
	} {
		before, err := json.Marshal(tc.query)
		if err != nil {
			t.Fatal(err)
		}
		service, body, calls := orderReadFixture("", "/api/v5.0/orders/aggregation/combined", tc.body, nil, 200,
			`{"data":{"items":[{"group_id":9007199254740993,"optimization_profile_id":"profile-one","group_column":"status","group_value":null,"orders_count":9007199254740995},{"group_id":"group-two","group_value":false}]}}`)
		items, err := service.GetOrderGroups(tc.query)
		if err != nil || len(items) != 2 || string(items[0]) != `{"group_id":9007199254740993,"optimization_profile_id":"profile-one","group_column":"status","group_value":null,"orders_count":9007199254740995}` ||
			string(items[1]) != `{"group_id":"group-two","group_value":false}` || *calls != 1 || !body.closed {
			t.Fatalf("group listing = (%v, %v)", items, err)
		}
		after, err := json.Marshal(tc.query)
		if err != nil || string(before) != string(after) {
			t.Fatal("group listing changed filter arrays")
		}
	}
}

func TestOrderReadsEmptyResponses(t *testing.T) {
	for _, response := range []string{`{}`, `{"results":null,"total":null}`, `{"results":[],"total":0}`} {
		service, body, calls := orderReadFixture("https://example.invalid/modules", "/api/v5.0/orders-platform", `{}`, nil, 200, response)
		page, err := service.SearchPlatformOrders(orders.PlatformSearchFields{}, nil)
		if err != nil || page == nil || len(page.Results) != 0 || (page.Results != nil) != strings.Contains(response, "[]") || (page.Total != nil) != strings.Contains(response, ":0") || *calls != 1 || !body.closed {
			t.Fatalf("empty search = (%v, %v)", page, err)
		}
	}
	for _, response := range []string{`{}`, `{"items":null,"next_page_cursor":null}`, `{"items":[],"next_page_cursor":""}`} {
		service, body, calls := orderReadFixture("https://example.invalid/modules", "/api/v5.0/orders/archive", `{}`, nil, 200, response)
		page, err := service.GetArchivedOrders(nil)
		if err != nil || page == nil || len(page.Items) != 0 || (page.Items != nil) != strings.Contains(response, "[]") || (page.NextPageCursor != nil) != strings.Contains(response, `:""`) || *calls != 1 || !body.closed {
			t.Fatalf("empty archive = (%v, %v)", page, err)
		}
	}
	for _, response := range []string{`{}`, `{"data":null}`, `{"data":{}}`, `{"data":{"items":null}}`, `{"data":{"items":[]}}`} {
		service, body, calls := orderReadFixture("https://example.invalid/modules", "/api/v5.0/orders/aggregation/combined", `{"filters":{"scheduled_for_range":[],"statuses":[]}}`, nil, 200, response)
		items, err := service.GetOrderGroups(&orders.GroupQuery{})
		if err != nil || len(items) != 0 || (items != nil) != strings.Contains(response, "[]") || *calls != 1 || !body.closed {
			t.Fatalf("empty groups = (%v, %v)", items, err)
		}
	}
}

var orderReadCalls = []struct {
	path, body string
	invalid    []string
	call       func(*orders.V5Service) (bool, error)
}{
	{"/api/v5.0/orders-platform", `{}`, []string{`{"results":{}}`, `{"total":"bad"}`, `{"fields":[17]}`}, func(service *orders.V5Service) (bool, error) {
		page, err := service.SearchPlatformOrders(orders.PlatformSearchFields{}, nil)
		return page == nil, err
	}},
	{"/api/v5.0/orders/archive", `{}`, []string{`{"items":{}}`, `{"next_page_cursor":17}`}, func(service *orders.V5Service) (bool, error) {
		page, err := service.GetArchivedOrders(nil)
		return page == nil, err
	}},
	{"/api/v5.0/orders/aggregation/combined", `{"filters":{"scheduled_for_range":[],"statuses":[]}}`, []string{`{"data":17}`, `{"data":{"items":{}}}`}, func(service *orders.V5Service) (bool, error) {
		items, err := service.GetOrderGroups(&orders.GroupQuery{})
		return items == nil, err
	}},
}

func TestOrderReadsErrors(t *testing.T) {
	for _, operation := range orderReadCalls {
		invalid := append([]string{"", "{", "null", "[]", `17`, `{} {}`}, operation.invalid...)
		for _, response := range invalid {
			service, body, calls := orderReadFixture("https://example.invalid/modules", operation.path, operation.body, nil, 200, response)
			if isNil, err := operation.call(service); !isNil || err == nil || *calls != 1 || !body.closed {
				t.Fatalf("invalid read response = (%v, %v)", isNil, err)
			}
		}
		for _, status := range []int{201, 202, 204, 404, 500} {
			service, body, calls := orderReadFixture("https://example.invalid/modules", operation.path, operation.body, nil, status, `{}`)
			if isNil, err := operation.call(service); !isNil || !errors.Is(err, route4me.InvalidStatusCode) || *calls != 1 || !body.closed {
				t.Fatalf("read HTTP failure = (%v, %v)", isNil, err)
			}
		}
		service, body, calls := orderReadFixture("https://example.invalid/modules", operation.path, operation.body, nil, 406, `{"errors":["synthetic rejection"]}`)
		if isNil, err := operation.call(service); !isNil || err == nil || err.Error() != "synthetic rejection" || *calls != 1 || !body.closed {
			t.Fatalf("read API failure = (%v, %v)", isNil, err)
		}
		service, body, calls = orderReadFixture("https://example.invalid/modules", operation.path, operation.body, nil, 200, "")
		body.Reader = io.MultiReader(strings.NewReader(`{}`), updatesReadError{})
		if isNil, err := operation.call(service); !isNil || !errors.Is(err, io.ErrUnexpectedEOF) || *calls != 1 || !body.closed {
			t.Fatalf("read-body failure = (%v, %v)", isNil, err)
		}
		service, _, calls = orderReadFixture("https://example.invalid/modules", operation.path, operation.body, nil, 200, "")
		failure := errors.New("synthetic order-read transport failure")
		service.Client.Client.Transport = exampleTransport(func(*http.Request) (*http.Response, error) {
			*calls++
			return nil, failure
		})
		if isNil, err := operation.call(service); !isNil || !errors.Is(err, failure) || *calls != 1 {
			t.Fatalf("read transport failure = (%v, %v)", isNil, err)
		}
	}
	service, _, calls := orderReadFixture("https://example.invalid/modules", "", "", nil, 200, "")
	if page, err := service.SearchPlatformOrders(nil, nil); page != nil || err == nil {
		t.Fatal("nil search payload was accepted")
	}
	if page, err := service.SearchPlatformOrders(orders.PlatformSearchFields{"filters": json.RawMessage(`{`)}, nil); page != nil || err == nil {
		t.Fatal("invalid search JSON was accepted")
	}
	if items, err := service.GetOrderGroups(nil); items != nil || err == nil {
		t.Fatal("nil group query was accepted")
	}
	for _, date := range []string{"", "2026-02-30", "2026-13-01", "2026-01-01T00:00:00Z"} {
		if items, err := service.GetOrderGroups(&orders.GroupQuery{ScheduledForRange: []string{date}}); items != nil || err == nil {
			t.Fatal("invalid scheduled date was accepted")
		}
	}
	if *calls != 0 {
		t.Fatal("invalid read input reached the transport")
	}
}

func ExampleV5Service_SearchPlatformOrders() {
	service, _, _ := orderReadFixture("https://example.invalid/modules", "/api/v5.0/orders-platform", `{"filters":{"day_added":{"start":"2026-01-01","end":"2026-01-31"}},"limit":10,"offset":0}`, nil, 200,
		`{"results":[{"order_uuid":"order-one","address_alias":"North Depot"}],"total":1}`)
	page, err := service.SearchPlatformOrders(orders.PlatformSearchFields{
		"filters": json.RawMessage(`{"day_added":{"start":"2026-01-01","end":"2026-01-31"}}`),
		"limit":   json.RawMessage(`10`), "offset": json.RawMessage(`0`),
	}, nil)
	if err != nil {
		fmt.Println("Search failed:", err)
		return
	}
	for _, row := range page.Results {
		fmt.Println(string(row))
	}
	// Output: {"order_uuid":"order-one","address_alias":"North Depot"}
}

func ExampleV5Service_GetArchivedOrders() {
	perPage := int64(10)
	service, _, _ := orderReadFixture("https://example.invalid/modules", "/api/v5.0/orders/archive", `{"per_page":10}`, nil, 200,
		`{"items":[{"order_id":101,"address_alias":"North Depot"}],"next_page_cursor":"next-page"}`)
	page, err := service.GetArchivedOrders(&orders.ArchiveQuery{PerPage: &perPage})
	if err != nil {
		fmt.Println("Archive listing failed:", err)
		return
	}
	fmt.Println("Archived records:", len(page.Items))
	if page.NextPageCursor != nil {
		fmt.Println("Next cursor:", *page.NextPageCursor)
	}
	// Output:
	// Archived records: 1
	// Next cursor: next-page
}

func ExampleV5Service_GetOrderGroups() {
	service, _, _ := orderReadFixture("https://example.invalid/modules", "/api/v5.0/orders/aggregation/combined",
		`{"filters":{"scheduled_for_range":["2026-01-01","2026-01-31"],"statuses":[0]}}`, nil, 200,
		`{"data":{"items":[{"group_id":"group-one","orders_count":2}]}}`)
	items, err := service.GetOrderGroups(&orders.GroupQuery{ScheduledForRange: []string{"2026-01-01", "2026-01-31"}, Statuses: []int64{0}})
	if err != nil {
		fmt.Println("Group listing failed:", err)
		return
	}
	for _, item := range items {
		fmt.Println(string(item))
	}
	// Output: {"group_id":"group-one","orders_count":2}
}
