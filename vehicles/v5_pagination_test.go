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

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/vehicles"
)

func TestV5VehiclesPaginationRequests(t *testing.T) {
	page, perPage, zero := uint(2), uint(3), uint(0)
	query := &vehicles.V5VehiclePageQuery{
		Page: &page, PerPage: &perPage, Show: "all", SearchQuery: "van +&?",
		OrderBy: []vehicles.V5VehicleSort{{Field: "vehicle_alias", Direction: "asc"}, {Field: "vehicle_type_id", Direction: "desc"}},
	}
	original := *query
	original.OrderBy = append([]vehicles.V5VehicleSort(nil), query.OrderBy...)
	for _, tc := range []struct {
		name  string
		query *vehicles.V5VehiclePageQuery
		want  url.Values
	}{
		{"defaults", nil, nil},
		{"empty query", &vehicles.V5VehiclePageQuery{}, nil},
		{"explicit zero", &vehicles.V5VehiclePageQuery{Page: &zero, PerPage: &zero}, url.Values{"page": {"0"}, "per_page": {"0"}}},
		{"filters and sorting", query, url.Values{
			"page": {"2"}, "per_page": {"3"}, "show": {"all"}, "search_query": {"van +&?"},
			"order_by[0][0]": {"vehicle_alias"}, "order_by[0][1]": {"asc"},
			"order_by[1][0]": {"vehicle_type_id"}, "order_by[1][1]": {"desc"},
		}},
		{"empty sort values", &vehicles.V5VehiclePageQuery{OrderBy: []vehicles.V5VehicleSort{{}}}, url.Values{"order_by[0][0]": {""}, "order_by[0][1]": {""}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service, fixture := newV5VehicleFixture(http.MethodGet, "/paginate", tc.want, "",
				`{"results":[{"vehicle_id":"van-1","vehicle_alias":"Delivery van","is_operational":false}]}`)
			items, err := service.ListPaginated(tc.query)
			if err != nil || len(items) != 1 || fixture.calls != 1 {
				t.Fatalf("ListPaginated returned %d items, %v after %d requests", len(items), err, fixture.calls)
			}
			if items[0].ID != "van-1" || items[0].Alias == nil || *items[0].Alias != "Delivery van" || items[0].IsOperational == nil || *items[0].IsOperational {
				t.Fatal("vehicle response fields were lost")
			}
		})
	}
	if !reflect.DeepEqual(*query, original) || page != 2 || perPage != 3 || zero != 0 {
		t.Fatal("pagination query was mutated")
	}
}

func TestV5VehiclesPaginationEmptyResults(t *testing.T) {
	for _, tc := range []struct {
		body    string
		wantNil bool
	}{
		{`{"results":[]}`, false},
		{`{"results":null}`, true},
		{`{}`, true},
	} {
		service, _ := newV5VehicleFixture(http.MethodGet, "/paginate", nil, "", tc.body)
		items, err := service.ListPaginated(nil)
		if err != nil || len(items) != 0 || (items == nil) != tc.wantNil {
			t.Fatalf("empty result changed: %v", err)
		}
	}
}

func TestV5VehiclesPaginationErrors(t *testing.T) {
	transportErr := errors.New("synthetic pagination transport failure")
	for _, tc := range []struct {
		name   string
		status int
		body   string
		broken bool
	}{
		{"transport", 0, "", false},
		{"HTTP", 406, `{"error":"synthetic rejection"}`, false},
		{"created", 201, `{"results":[]}`, false},
		{"no content", 204, "", false},
		{"JSON", 200, `{`, false},
		{"read", 200, "", true},
		{"HTTP read", 500, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service, fixture := newV5VehicleFixture(http.MethodGet, "/paginate", nil, "", tc.body)
			fixture.status = tc.status
			body := &v5VehicleObservedBody{reader: strings.NewReader(tc.body)}
			fixture.responseBody = body
			if tc.broken {
				body.reader = v5VehicleReadFailure{}
			}
			if tc.name == "transport" {
				fixture.transportErr = transportErr
			}
			items, err := service.ListPaginated(nil)
			if items != nil || err == nil || fixture.calls != 1 {
				t.Fatalf("unexpected failure result: %v", err)
			}
			if tc.name != "transport" && !body.closed {
				t.Fatal("response body was not closed")
			}
			switch {
			case tc.name == "transport":
				if !errors.Is(err, transportErr) {
					t.Fatalf("transport error changed: %v", err)
				}
			case tc.broken:
				if !errors.Is(err, io.ErrUnexpectedEOF) {
					t.Fatalf("read error changed: %v", err)
				}
			case tc.name == "JSON":
				var syntaxErr *json.SyntaxError
				if !errors.As(err, &syntaxErr) {
					t.Fatalf("JSON error changed: %v", err)
				}
			default:
				var statusErr *vehicles.HTTPError
				if !errors.Is(err, route4me.InvalidStatusCode) || !errors.As(err, &statusErr) || statusErr.StatusCode != tc.status || string(statusErr.Body) != tc.body {
					t.Fatalf("HTTP status/body changed: %v", err)
				}
			}
		})
	}
}

func ExampleV5Service_ListPaginated() {
	page, perPage := uint(2), uint(2)
	service, _ := newV5VehicleFixture(http.MethodGet, "/paginate", url.Values{
		"page": {"2"}, "per_page": {"2"}, "show": {"active"}, "search_query": {"van"},
		"order_by[0][0]": {"vehicle_alias"}, "order_by[0][1]": {"asc"},
	}, "", `{"results":[{"vehicle_id":"van-3"},{"vehicle_id":"van-4"}]}`)
	items, err := service.ListPaginated(&vehicles.V5VehiclePageQuery{
		Page: &page, PerPage: &perPage, Show: "active", SearchQuery: "van",
		OrderBy: []vehicles.V5VehicleSort{{Field: "vehicle_alias", Direction: "asc"}},
	})
	if err != nil {
		fmt.Println("Vehicle page failed:", err)
		return
	}
	for _, vehicle := range items {
		fmt.Println(vehicle.ID)
	}
	// Output:
	// van-3
	// van-4
}
