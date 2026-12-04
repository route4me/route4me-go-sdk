package vehicles_test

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
	"github.com/route4me/route4me-go-sdk/vehicles"
)

// The complete request is checked in memory, with no provider fallback.
func legacyVehicleFixture(baseURL, path string, query url.Values, response string) (*vehicles.Service, *bulkFixture) {
	const key = "synthetic +&? key"
	client := route4me.NewClient(key)
	if baseURL == "" {
		baseURL = "https://www.route4me.com"
	} else {
		client = route4me.NewClientWithOptions(key, 13*time.Second, baseURL)
	}
	expected, err := url.Parse(baseURL)
	if err != nil {
		panic(err)
	}
	wantQuery := url.Values{"api_key": {key}, "format": {"json"}}
	for name, values := range query {
		wantQuery[name] = append([]string(nil), values...)
	}
	fixture := &bulkFixture{status: http.StatusOK, body: &bulkBody{Reader: strings.NewReader(response)}}
	client.Client.Transport = bulkTransport(func(request *http.Request) (*http.Response, error) {
		fixture.calls++
		if fixture.calls != 1 || request.Method != http.MethodGet || request.URL.Scheme != expected.Scheme || request.URL.Host != expected.Host ||
			request.URL.EscapedPath() != expected.EscapedPath()+path || !reflect.DeepEqual(request.URL.Query(), wantQuery) ||
			request.ContentLength != 0 || request.Header.Get("Content-Type") != "" {
			return nil, errors.New("unexpected legacy vehicle request")
		}
		if request.Body != nil {
			defer request.Body.Close()
			body, err := io.ReadAll(request.Body)
			if err != nil || len(body) != 0 {
				return nil, errors.New("unexpected legacy vehicle body")
			}
		}
		if fixture.failure != nil {
			return nil, fixture.failure
		}
		return &http.Response{StatusCode: fixture.status, Body: fixture.body}, nil
	})
	return &vehicles.Service{Client: client}, fixture
}

func TestLegacyVehiclePaginationOffset(t *testing.T) {
	zero, large := int64(0), int64(9007199254740993)
	for _, baseURL := range []string{"", "https://example.invalid/custom"} {
		for _, tc := range []struct {
			query *vehicles.VehicleOffsetQuery
			want  url.Values
		}{
			{nil, nil},
			{&vehicles.VehicleOffsetQuery{}, nil},
			{&vehicles.VehicleOffsetQuery{Offset: &zero, Limit: &large}, url.Values{"offset": {"0"}, "limit": {"9007199254740993"}}},
		} {
			service, fixture := legacyVehicleFixture(baseURL, "/api/vehicles/view_vehicles.php", tc.want, `[{"vehicle_id":"van-1","member_id":9007199254740993,"vehicle_alias":"Delivery van"}]`)
			client, transport, timeout := service.Client.Client, service.Client.Client.Transport, service.Client.Client.Timeout
			before, _ := json.Marshal(tc.query)
			result, err := service.GetVehiclesPage(tc.query)
			if err != nil || len(result) != 1 || result[0].ID != "van-1" || result[0].MemberID != 9007199254740993 || fixture.calls != 1 || !fixture.body.closed {
				t.Fatalf("offset list failed: %v", err)
			}
			after, _ := json.Marshal(tc.query)
			if string(before) != string(after) || service.Client.Client != client || reflect.ValueOf(client.Transport).Pointer() != reflect.ValueOf(transport).Pointer() || client.Timeout != timeout {
				t.Fatal("caller input or configured client changed")
			}
		}
	}
	service, fixture := legacyVehicleFixture("", "/api/vehicles/view_vehicles.php", nil, `[]`)
	if result, err := service.GetVehicles(); err != nil || result == nil || len(result) != 0 || fixture.calls != 1 || !fixture.body.closed {
		t.Fatal("original GetVehicles behavior changed")
	}
}

func TestLegacyVehiclePaginationRequests(t *testing.T) {
	zero, large := int64(0), int64(9007199254740993)
	for _, baseURL := range []string{"https://wh.route4me.com/modules", "https://example.invalid/custom"} {
		for _, tc := range []struct {
			query *vehicles.LegacyVehiclePageQuery
			want  url.Values
		}{
			{nil, url.Values{"with_pagination": {"true"}}},
			{&vehicles.LegacyVehiclePageQuery{}, url.Values{"with_pagination": {"true"}}},
			{&vehicles.LegacyVehiclePageQuery{Page: &zero, PerPage: &large}, url.Values{"with_pagination": {"true"}, "page": {"0"}, "perPage": {"9007199254740993"}}},
		} {
			service, fixture := legacyVehicleFixture(baseURL, "/api/vehicles", tc.want, `{"data":[]}`)
			client, transport, timeout := service.Client.Client, service.Client.Client.Transport, service.Client.Client.Timeout
			before, _ := json.Marshal(tc.query)
			result, err := service.ListPaginated(tc.query)
			if err != nil || result == nil || result.Data == nil || len(result.Data) != 0 || fixture.calls != 1 || !fixture.body.closed {
				t.Fatalf("legacy page failed: %v", err)
			}
			after, _ := json.Marshal(tc.query)
			if string(before) != string(after) || service.Client.Client != client || reflect.ValueOf(client.Transport).Pointer() != reflect.ValueOf(transport).Pointer() || client.Timeout != timeout {
				t.Fatal("caller input or configured client changed")
			}
		}
	}
}

func TestLegacyVehiclePaginationMetadata(t *testing.T) {
	const response = `{"current_page":0,"data":[{"vehicle_id":"van-2","vehicle_type_id":"van","member_id":9007199254740993,"future":1.2300},{"vehicle_id":"van-1","vehicle_type_id":7}],"first_page_url":"https://other.invalid/first","from":0,"last_page":9,"last_page_url":"https://other.invalid/last","next_page_url":"https://other.invalid/next","path":"https://other.invalid/list","per_page":10,"prev_page_url":null,"to":2,"total":9007199254740993,"future_setting":{"enabled":false}}`
	service, fixture := legacyVehicleFixture("https://wh.route4me.com/modules", "/api/vehicles", url.Values{"with_pagination": {"true"}}, response)
	result, err := service.ListPaginated(nil)
	if err != nil || result == nil || fixture.calls != 1 || !fixture.body.closed || len(result.Data) != 2 || string(result.Raw) != response {
		t.Fatalf("page metadata failed: %v", err)
	}
	if result.CurrentPage == nil || result.CurrentPage.String() != "0" || result.From == nil || result.From.String() != "0" || result.LastPage == nil || result.LastPage.String() != "9" || result.PerPage == nil || result.PerPage.String() != "10" || result.To == nil || result.To.String() != "2" || result.Total == nil || result.Total.String() != "9007199254740993" ||
		result.FirstPageURL == nil || *result.FirstPageURL != "https://other.invalid/first" || result.LastPageURL == nil || *result.LastPageURL != "https://other.invalid/last" || result.NextPageURL == nil || *result.NextPageURL != "https://other.invalid/next" || result.Path == nil || *result.Path != "https://other.invalid/list" || result.PrevPageURL != nil ||
		string(result.Data[0]) != `{"vehicle_id":"van-2","vehicle_type_id":"van","member_id":9007199254740993,"future":1.2300}` || string(result.Data[1]) != `{"vehicle_id":"van-1","vehicle_type_id":7}` {
		t.Fatal("metadata, numeric precision, mixed fields or order changed")
	}
	for _, payload := range []string{`{}`, `{"data":null,"total":null}`, `{"data":[],"total":0}`} {
		service, fixture = legacyVehicleFixture("https://example.invalid", "/api/vehicles", url.Values{"with_pagination": {"true"}}, payload)
		result, err = service.ListPaginated(nil)
		if err != nil || result == nil || fixture.calls != 1 || !fixture.body.closed || string(result.Raw) != payload || (result.Data != nil) != strings.Contains(payload, `"data":[]`) {
			t.Fatal("missing, null or empty metadata changed")
		}
	}
}

func TestLegacyVehiclePaginationErrors(t *testing.T) {
	for _, module := range []bool{false, true} {
		for _, tc := range []struct {
			name, body string
			status     int
			readError  bool
		}{
			{"syntax", `{`, 200, false},
			{"scalar", `true`, 200, false},
			{"accepted", `{}`, 202, false},
			{"no content", "", 204, false},
			{"server", "unavailable", 503, false},
			{"API", `{"errors":["synthetic error"]}`, 400, false},
			{"read", `{}`, 200, true},
		} {
			path, query := "/api/vehicles/view_vehicles.php", url.Values{}
			if module {
				path, query = "/api/vehicles", url.Values{"with_pagination": {"true"}}
			}
			service, fixture := legacyVehicleFixture("https://example.invalid", path, query, tc.body)
			fixture.status = tc.status
			if tc.readError {
				fixture.body.Reader = io.MultiReader(fixture.body.Reader, bulkReadError{})
			}
			var err error
			if module {
				var result *vehicles.LegacyVehiclePage
				result, err = service.ListPaginated(nil)
				if result != nil {
					t.Fatal("failed page returned a result")
				}
			} else {
				var result []vehicles.Vehicle
				result, err = service.GetVehiclesPage(nil)
				if result != nil {
					t.Fatal("failed list returned a result")
				}
			}
			if err == nil || fixture.calls != 1 || !fixture.body.closed {
				t.Fatal("expected one failed request with closed response")
			}
			if tc.readError && !errors.Is(err, io.ErrUnexpectedEOF) || tc.name == "API" && err.Error() != "synthetic error" || tc.status != 200 && tc.name != "API" && !errors.Is(err, route4me.InvalidStatusCode) {
				t.Fatal("shared client error changed")
			}
		}
	}
	for _, payload := range []string{`null`, `[]`, `{"data":{}}`, `{"total":"invalid"}`, `{} {}`} {
		service, _ := legacyVehicleFixture("https://example.invalid", "/api/vehicles", url.Values{"with_pagination": {"true"}}, payload)
		if result, err := service.ListPaginated(nil); err == nil || result != nil {
			t.Fatal("invalid page returned a result")
		}
	}
	for _, module := range []bool{false, true} {
		path, query := "/api/vehicles/view_vehicles.php", url.Values{}
		if module {
			path, query = "/api/vehicles", url.Values{"with_pagination": {"true"}}
		}
		service, fixture := legacyVehicleFixture("https://example.invalid", path, query, `{}`)
		failure := errors.New("synthetic transport failure")
		fixture.failure = failure
		var err error
		if module {
			_, err = service.ListPaginated(nil)
		} else {
			_, err = service.GetVehiclesPage(nil)
		}
		if !errors.Is(err, failure) || fixture.calls != 1 {
			t.Fatal("transport error changed")
		}
	}
}

func ExampleService_GetVehiclesPage() {
	// This fixture uses NewClient's published www host and installs an in-memory
	// transport. For account requests, configure Service.Client with the API key.
	service, _ := legacyVehicleFixture("", "/api/vehicles/view_vehicles.php", url.Values{"offset": {"0"}, "limit": {"2"}}, `[{"vehicle_id":"van-1"}]`)
	offset, limit := int64(0), int64(2)
	items, err := service.GetVehiclesPage(&vehicles.VehicleOffsetQuery{Offset: &offset, Limit: &limit})
	if err != nil {
		fmt.Println("Vehicle list failed:", err)
		return
	}
	for _, item := range items {
		fmt.Println(item.ID)
	}
	// Output: van-1
}

func ExampleService_ListPaginated() {
	// Configure Service.Client with route4me.NewClientWithOptions(apiKey,
	// timeout, "https://wh.route4me.com/modules") for the published legacy
	// modules endpoint. This fixture installs a strict offline transport first.
	service, _ := legacyVehicleFixture("https://wh.route4me.com/modules", "/api/vehicles", url.Values{"with_pagination": {"true"}, "page": {"1"}, "perPage": {"2"}}, `{"current_page":1,"data":[{"vehicle_id":"van-1"}],"total":3}`)
	page, perPage := int64(1), int64(2)
	result, err := service.ListPaginated(&vehicles.LegacyVehiclePageQuery{Page: &page, PerPage: &perPage})
	if err != nil {
		fmt.Println("Vehicle page failed:", err)
		return
	}
	fmt.Println(result.CurrentPage.String(), len(result.Data), result.Total.String())
	// Output: 1 1 3
}
