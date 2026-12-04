package routing_test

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
	"github.com/route4me/route4me-go-sdk/routing"
)

var routeListReads = []struct {
	name, path, empty string
	get               func(*routing.V5Service, *routing.RouteListQuery) ([]json.RawMessage, error)
}{
	{"array", "/api/v5.0/routes", `[]`, (*routing.V5Service).GetRoutes},
	{"page", "/api/v5.0/routes/list", `{"data":[]}`, func(service *routing.V5Service, query *routing.RouteListQuery) ([]json.RawMessage, error) {
		page, err := service.GetRoutesList(query)
		if err != nil {
			return nil, err
		}
		return page.Data, nil
	}},
}

// The fixture makes no network calls, including when checking the default host.
func routeListFixture(baseURL, path, expectedBody, response string, query url.Values, status int) (*routing.V5Service, *int, *routeStatusBody) {
	const apiKey = "synthetic +&? key"
	var service *routing.V5Service
	if baseURL == "" {
		service = routing.NewV5Service(apiKey)
		baseURL = "https://wh.route4me.com/modules"
	} else {
		service = routing.NewV5ServiceWithOptions(apiKey, 9*time.Second, baseURL)
	}
	expected, err := url.Parse(baseURL)
	if err != nil {
		panic(err)
	}
	expectedQuery := url.Values{"api_key": {apiKey}, "format": {"json"}}
	for key, values := range query {
		expectedQuery[key] = append([]string(nil), values...)
	}
	calls := 0
	body := &routeStatusBody{Reader: strings.NewReader(response)}
	service.Client.Client.Transport = calendarTransport(func(request *http.Request) (*http.Response, error) {
		calls++
		if calls != 1 || request.Method != http.MethodPost || request.URL.Scheme != expected.Scheme || request.URL.Host != expected.Host || request.URL.EscapedPath() != expected.EscapedPath()+path ||
			!reflect.DeepEqual(request.URL.Query(), expectedQuery) || request.Header.Get("Content-Type") != "application/json" || request.Body == nil {
			return nil, errors.New("unexpected route-list request")
		}
		defer request.Body.Close()
		sent, err := io.ReadAll(request.Body)
		if err != nil || strings.TrimSpace(string(sent)) != expectedBody {
			return nil, errors.New("unexpected route-list body")
		}
		return &http.Response{StatusCode: status, Body: body}, nil
	})
	return service, &calls, body
}

func TestV5RouteListsRequests(t *testing.T) {
	for _, operation := range routeListReads {
		for _, baseURL := range []string{"", "https://example.invalid/custom/modules"} {
			for _, query := range []*routing.RouteListQuery{nil, {}} {
				service, calls, body := routeListFixture(baseURL, operation.path, `{}`, operation.empty, nil, 200)
				client := service.Client.Client
				result, err := operation.get(service, query)
				if err != nil || result == nil || len(result) != 0 || *calls != 1 || !body.closed {
					t.Fatalf("%s default request failed: %v", operation.name, err)
				}
				wantTimeout := 9 * time.Second
				if baseURL == "" {
					wantTimeout = route4me.DefaultTimeout
				}
				if service.Client.Client != client || client.Timeout != wantTimeout {
					t.Fatal("configured HTTP client changed")
				}
			}
		}
		falseFlag, trueFlag := false, true
		zero, offset := uint64(0), uint64(9007199254740993)
		page, perPage := int64(0), int64(17)
		routeID, text, empty := "query-id", "synthetic +&? search", ""
		query := &routing.RouteListQuery{
			RouteID: &routeID, Directions: &falseFlag, RoutePathOutput: &empty, DeviceTrackingHistory: &trueFlag,
			Limit: &zero, Offset: &offset, StartDate: &empty, EndDate: &text, UseTimezone: &falseFlag, Timezone: &text,
			UseCombinedTimestamp: &trueFlag, Original: &falseFlag, Notes: &trueFlag, OrderInventory: &falseFlag,
			Query: &text, BundlingItems: &trueFlag, CompressPathPoints: &falseFlag, Page: &page, PerPage: &perPage,
			Filters: routing.RouteListFilters{"route_id": json.RawMessage(`"body-id"`), "threshold": json.RawMessage(`9007199254740993`)},
		}
		expected := url.Values{
			"route_id": {routeID}, "directions": {"0"}, "route_path_output": {""}, "device_tracking_history": {"1"},
			"limit": {"0"}, "offset": {"9007199254740993"}, "start_date": {""}, "end_date": {text}, "use_timezone": {"0"}, "timezone": {text},
			"use_combined_timestamp": {"1"}, "original": {"0"}, "notes": {"1"}, "order_inventory": {"0"},
			"query": {text}, "bundling_items": {"1"}, "compress_path_points": {"0"}, "page": {"0"}, "per_page": {"17"},
		}
		before, _ := json.Marshal(query)
		service, calls, body := routeListFixture("https://example.invalid", operation.path, `{"filters":{"route_id":"body-id","threshold":9007199254740993}}`, operation.empty, expected, 200)
		if _, err := operation.get(service, query); err != nil || *calls != 1 || !body.closed {
			t.Fatalf("%s populated query failed: %v", operation.name, err)
		}
		after, _ := json.Marshal(query)
		if string(before) != string(after) {
			t.Fatal("caller query or filters changed")
		}
		service, _, _ = routeListFixture("https://example.invalid", operation.path, `{"filters":{}}`, operation.empty, nil, 200)
		if _, err := operation.get(service, &routing.RouteListQuery{Filters: routing.RouteListFilters{}}); err != nil {
			t.Fatalf("empty filters object changed: %v", err)
		}
	}
}

func TestV5RouteListsRetainedRequests(t *testing.T) {
	for _, operation := range routeListReads {
		search := "original + query"
		filter := json.RawMessage(`"first"`)
		query := &routing.RouteListQuery{Query: &search, Filters: routing.RouteListFilters{"name": filter}}
		service := routing.NewV5ServiceWithOptions("sample", 0, "https://example.invalid")
		var retained *http.Request
		service.Client.Client.Transport = calendarTransport(func(req *http.Request) (*http.Response, error) {
			retained = req
			defer req.Body.Close()
			// A transport may retain the request while the caller reuses its query.
			search = "changed"
			filter[1] = 'X'
			*query = routing.RouteListQuery{}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(operation.empty)), Request: req}, nil
		})
		if _, err := operation.get(service, query); err != nil {
			t.Fatal(err)
		}
		wantQuery := url.Values{"api_key": {"sample"}, "format": {"json"}, "query": {"original + query"}}
		if retained == nil || retained.URL.RawQuery != wantQuery.Encode() || retained.GetBody == nil {
			t.Fatal("retained request lost the encoded query or body replay")
		}
		body, err := retained.GetBody()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(body)
		body.Close()
		if err != nil || string(data) != "{\"filters\":{\"name\":\"first\"}}\n" {
			t.Fatal("retained request body changed when the caller reused the query")
		}
	}
}

func TestV5RouteListsResponse(t *testing.T) {
	const rows = `[{"route_id":"second","member_id":9007199254740993,"addresses":[{"lat":0.1234567890123456789,"custom_data":{"future":false}}]},{"route_id":"first","future":null},{"route_id":"second"}]`
	service, _, _ := routeListFixture("https://example.invalid", "/api/v5.0/routes", `{}`, rows, nil, 200)
	result, err := service.GetRoutes(nil)
	if err != nil || len(result) != 3 || string(result[0]) != `{"route_id":"second","member_id":9007199254740993,"addresses":[{"lat":0.1234567890123456789,"custom_data":{"future":false}}]}` || string(result[1]) != `{"route_id":"first","future":null}` || string(result[2]) != `{"route_id":"second"}` {
		t.Fatalf("route rows lost order, fields or precision: %v", err)
	}
	const links = `{"next":"https://example.invalid/unfollowed?page=2","prev":null,"future":"retained"}`
	const meta = `{"total":9007199254740993,"current_page":0,"future":{"fraction":0.1234567890123456789}}`
	const response = `{"data":` + rows + `,"links":` + links + `,"meta":` + meta + `,"future_top":false}`
	service, calls, body := routeListFixture("", "/api/v5.0/routes/list", `{}`, response, nil, 200)
	page, err := service.GetRoutesList(nil)
	if err != nil || page == nil || !reflect.DeepEqual(page.Data, result) || string(page.Links) != links || string(page.Meta) != meta || string(page.Raw) != response || *calls != 1 || !body.closed {
		t.Fatalf("page metadata, raw values or request count changed: %v", err)
	}
	for _, response := range []string{`{}`, `{"data":null,"links":null,"meta":null}`, `{"data":[],"links":{},"meta":{}}`} {
		service, _, _ = routeListFixture("https://example.invalid", "/api/v5.0/routes/list", `{}`, response, nil, 200)
		page, err = service.GetRoutesList(nil)
		if err != nil || page == nil || string(page.Raw) != response || len(page.Data) != 0 {
			t.Fatalf("optional page fields changed: %v", err)
		}
		if strings.Contains(response, `"data":[]`) && page.Data == nil {
			t.Fatal("empty data array became nil")
		}
	}
	service, _, _ = routeListFixture("https://example.invalid", "/api/v5.0/routes", `{}`, `null`, nil, 200)
	if result, err := service.GetRoutes(nil); err != nil || result != nil {
		t.Fatalf("null route array changed: %v", err)
	}
}

func TestV5RouteListsErrors(t *testing.T) {
	for _, operation := range routeListReads {
		for _, tc := range []struct {
			name, response string
			status         int
			readError      bool
		}{
			{"syntax", `{`, 200, false}, {"trailing", operation.empty + ` {}`, 200, false},
			{"wrong shape", `"unexpected"`, 200, false}, {"created", operation.empty, 201, false},
			{"no content", ``, 204, false}, {"HTTP", `unavailable`, 503, false},
			{"API", `{"errors":["synthetic error"]}`, 400, false}, {"read", operation.empty, 200, true},
		} {
			t.Run(operation.name+"/"+tc.name, func(t *testing.T) {
				service, calls, body := routeListFixture("https://example.invalid", operation.path, `{}`, tc.response, nil, tc.status)
				if tc.readError {
					body.Reader = io.MultiReader(body.Reader, dataTableReadError{})
				}
				result, err := operation.get(service, nil)
				if result != nil || err == nil || *calls != 1 || !body.closed {
					t.Fatal("expected one failed request with no partial result")
				}
				if tc.readError && !errors.Is(err, io.ErrUnexpectedEOF) {
					t.Fatal("read error lost")
				}
				if tc.name == "API" && err.Error() != "synthetic error" {
					t.Fatal("shared API error behavior changed")
				}
				if tc.status != 200 && tc.name != "API" && !errors.Is(err, route4me.InvalidStatusCode) {
					t.Fatal("shared HTTP error behavior changed")
				}
			})
		}
		service, calls, _ := routeListFixture("https://example.invalid", operation.path, `{}`, operation.empty, nil, 200)
		if result, err := operation.get(service, &routing.RouteListQuery{Filters: routing.RouteListFilters{"invalid": json.RawMessage(`{`)}}); result != nil || err == nil || *calls != 0 {
			t.Fatal("invalid filter JSON reached transport")
		}
		failure := errors.New("synthetic transport failure")
		service.Client.Client.Transport = calendarTransport(func(*http.Request) (*http.Response, error) { return nil, failure })
		if result, err := operation.get(service, nil); result != nil || !errors.Is(err, failure) {
			t.Fatal("transport error lost")
		}
	}
	service, _, _ := routeListFixture("https://example.invalid", "/api/v5.0/routes/list", `{}`, `null`, nil, 200)
	if page, err := service.GetRoutesList(nil); page != nil || err == nil {
		t.Fatal("null page was not rejected")
	}
}

func ExampleV5Service_GetRoutes() {
	// The strict synthetic transport replaces the HTTP transport before any call.
	service, _, _ := routeListFixture("https://example.invalid", "/api/v5.0/routes", `{}`,
		`[{"route_id":"route-one"},{"route_id":"route-two"}]`, url.Values{"limit": {"2"}, "offset": {"0"}}, 200)
	limit, offset := uint64(2), uint64(0)
	routes, err := service.GetRoutes(&routing.RouteListQuery{Limit: &limit, Offset: &offset})
	if err != nil {
		fmt.Println("List failed:", err)
		return
	}
	fmt.Println(len(routes), string(routes[0]))
	// Output: 2 {"route_id":"route-one"}
}

func ExampleV5Service_GetRoutesList() {
	// For a configured account, use NewV5Service with its API key. This example
	// handles the request entirely in memory and does not follow returned links.
	service, _, _ := routeListFixture("https://example.invalid", "/api/v5.0/routes/list", `{"filters":{"route_id":"route-one"}}`,
		`{"data":[{"route_id":"route-one"}],"links":{"next":null},"meta":{"total":1}}`, url.Values{"page": {"1"}, "per_page": {"10"}}, 200)
	pageNumber, perPage := int64(1), int64(10)
	page, err := service.GetRoutesList(&routing.RouteListQuery{Page: &pageNumber, PerPage: &perPage, Filters: routing.RouteListFilters{"route_id": json.RawMessage(`"route-one"`)}})
	if err != nil {
		fmt.Println("Page failed:", err)
		return
	}
	fmt.Println(len(page.Data), string(page.Meta))
	// Output: 1 {"total":1}
}
