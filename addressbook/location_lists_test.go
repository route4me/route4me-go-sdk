package addressbook_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/addressbook"
)

const locationListTestPath = "/api/v5.0/address-book/locations/list"

var locationListOperations = []struct {
	name, path, valid string
	call              func(*addressbook.V5Service, *addressbook.LocationListRequest) error
}{
	{"list", locationListTestPath, `{"items":[]}`, func(s *addressbook.V5Service, input *addressbook.LocationListRequest) error {
		_, err := s.GetLocationsList(input)
		return err
	}},
	{"combined", locationListTestPath + "/combined", `{"data":{"items":[]},"config":{}}`, func(s *addressbook.V5Service, input *addressbook.LocationListRequest) error {
		_, err := s.GetLocationsCombined(input)
		return err
	}},
}

func TestLocationListsRequests(t *testing.T) {
	for _, operation := range locationListOperations {
		for _, baseURL := range []string{"", "https://locations.invalid/prefix"} {
			t.Run(operation.name+baseURL, func(t *testing.T) {
				service, fixture := newLocationTypeFixture(baseURL, "POST", operation.path, `{}`, operation.valid)
				client := service.Client.Client
				redirects := 0
				client.CheckRedirect = func(*http.Request, []*http.Request) error { redirects++; return nil }
				policy := reflect.ValueOf(client.CheckRedirect).Pointer()
				if err := operation.call(service, &addressbook.LocationListRequest{}); err != nil || fixture.calls != 1 || fixture.body.closed != 1 {
					t.Fatalf("list request failed: %v", err)
				}
				wantTimeout := 11 * time.Second
				if baseURL == "" {
					wantTimeout = route4me.DefaultTimeout
				}
				if service.Client.Client != client || client.Transport != fixture || client.Timeout != wantTimeout || reflect.ValueOf(client.CheckRedirect).Pointer() != policy || redirects != 0 {
					t.Fatal("configured client changed")
				}
			})
		}
		t.Run(operation.name+" full body", func(t *testing.T) {
			filters := addressbook.LocationListFilters{
				"address_id":       json.RawMessage(`[184467440737095516160,0,184467440737095516160]`),
				"bounding_box":     json.RawMessage(`{"top":0,"left":1.1234567890123456789}`),
				"is_depot":         json.RawMessage(`[false]`),
				"location_type_id": json.RawMessage(`["synthetic-type"]`),
				"search_query":     json.RawMessage(`""`),
			}
			zero, empty := int64(0), ""
			sorting := [][]string{{"address_id", "desc"}, {"address_alias", "asc"}}
			fields := []string{"address_id", "address_alias"}
			input := &addressbook.LocationListRequest{Filters: &filters, SelectedAreas: json.RawMessage(`{"synthetic":[]}`), OrderBy: &sorting, Page: &zero, PerPage: &zero, GroupBy: &empty, SelectedFields: &fields}
			before, err := json.Marshal(input)
			if err != nil {
				t.Fatal(err)
			}
			payload := `{"filters":{"address_id":[184467440737095516160,0,184467440737095516160],"bounding_box":{"top":0,"left":1.1234567890123456789},"is_depot":[false],"location_type_id":["synthetic-type"],"search_query":""},"selected_areas":{"synthetic":[]},"order_by":[["address_id","desc"],["address_alias","asc"]],"page":0,"per_page":0,"group_by":"","selected_fields":["address_id","address_alias"]}`
			service, fixture := newLocationTypeFixture("https://locations.invalid", "POST", operation.path, payload, operation.valid)
			if err := operation.call(service, input); err != nil || fixture.calls != 1 || fixture.body.closed != 1 {
				t.Fatalf("explicit fields failed: %v", err)
			}
			after, err := json.Marshal(input)
			if err != nil || string(before) != string(after) {
				t.Fatal("request input changed")
			}
		})
		for _, tc := range []struct {
			name    string
			input   *addressbook.LocationListRequest
			payload string
		}{
			{"empty fields", &addressbook.LocationListRequest{Filters: &addressbook.LocationListFilters{}, OrderBy: &[][]string{}, SelectedFields: &[]string{}}, `{"filters":{},"order_by":[],"selected_fields":[]}`},
			{"null fields", &addressbook.LocationListRequest{Filters: new(addressbook.LocationListFilters), SelectedAreas: json.RawMessage(`null`), OrderBy: new([][]string), SelectedFields: new([]string)}, `{"filters":null,"selected_areas":null,"order_by":null,"selected_fields":null}`},
		} {
			t.Run(operation.name+tc.name, func(t *testing.T) {
				service, fixture := newLocationTypeFixture("https://locations.invalid", "POST", operation.path, tc.payload, operation.valid)
				if err := operation.call(service, tc.input); err != nil || fixture.calls != 1 || fixture.body.closed != 1 {
					t.Fatalf("field presence failed: %v", err)
				}
			})
		}
	}
}

func TestLocationListsResponses(t *testing.T) {
	t.Run("list precision and raw", func(t *testing.T) {
		body := `{"items":[{"address_id":184467440737095516160,"lat":1.1234567890123456789,"address_alias":null,"future":{"flag":false}},{"address_id":0}],"total_items_count":184467440737095516160,"future_page":true}`
		service, fixture := newLocationTypeFixture("https://locations.invalid", "POST", locationListTestPath, `{}`, body)
		result, err := service.GetLocationsList(&addressbook.LocationListRequest{})
		if err != nil || result == nil || len(result.Items) != 2 || string(result.Items[0]["address_id"]) != "184467440737095516160" || string(result.Items[0]["lat"]) != "1.1234567890123456789" || string(result.Items[0]["address_alias"]) != "null" || string(result.Items[0]["future"]) != `{"flag":false}` || string(result.Items[1]["address_id"]) != "0" || result.TotalItemsCount.String() != "184467440737095516160" || string(result.Raw) != body || fixture.calls != 1 || fixture.body.closed != 1 {
			t.Fatal("list response lost precision, fields or order")
		}
		result.Raw[0] = '['
		result.Items[0]["address_id"][0] = '9'
		if string(result.Items[1]["address_id"]) != "0" || result.TotalItemsCount.String() != "184467440737095516160" {
			t.Fatal("decoded values share mutable storage")
		}
	})
	t.Run("combined metadata", func(t *testing.T) {
		body := `{"data":{"items":[{"address_id":9007199254740993,"future":[]},{"address_id":0}],"current_page_index":0,"total_items_count":9007199254740993,"groups_subtotals":{"synthetic":184467440737095516160},"extended_groups_subtotals":null,"group_by":"","current_sorting":[["address_id","desc"]],"current_filter_data":[],"totals":[0],"columns":[{"id":"synthetic","sortable":false}],"columns_configurator_key":"synthetic-key","columns_configurator_route_names":{"get":"synthetic-read"}},"config":{"unknown":{"precise":1.1234567890123456789}},"future_root":null}`
		service, fixture := newLocationTypeFixture("https://locations.invalid", "POST", locationListTestPath+"/combined", `{}`, body)
		result, err := service.GetLocationsCombined(&addressbook.LocationListRequest{})
		if err != nil || result == nil || result.Data == nil || len(result.Data.Items) != 2 {
			t.Fatal("combined response failed")
		}
		data := result.Data
		if string(data.Items[0]["address_id"]) != "9007199254740993" || string(data.Items[1]["address_id"]) != "0" || data.CurrentPageIndex.String() != "0" || data.TotalItemsCount.String() != "9007199254740993" || string(data.GroupsSubtotals) != `{"synthetic":184467440737095516160}` || string(data.ExtendedGroupsSubtotals) != "null" || *data.GroupBy != "" || string(data.CurrentSorting) != `[["address_id","desc"]]` || string(data.CurrentFilterData) != `[]` || string(data.Totals) != `[0]` || string(data.Columns) != `[{"id":"synthetic","sortable":false}]` || *data.ColumnsConfiguratorKey != "synthetic-key" || string(data.ColumnsConfiguratorRouteNames) != `{"get":"synthetic-read"}` || string(result.Config) != `{"unknown":{"precise":1.1234567890123456789}}` || string(result.Raw) != body || fixture.calls != 1 || fixture.body.closed != 1 {
			t.Fatal("combined metadata changed")
		}
	})
	for _, body := range []string{`{}`, `{"items":null}`, `{"items":[]}`, `{"items":[],"total_items_count":0}`, `{"items":[],"total_items_count":null}`} {
		t.Run("list "+body, func(t *testing.T) {
			service, fixture := newLocationTypeFixture("https://locations.invalid", "POST", locationListTestPath, `{}`, body)
			got, err := service.GetLocationsList(&addressbook.LocationListRequest{})
			if err != nil || got == nil || (got.Items != nil) != strings.Contains(body, `"items":[]`) || (got.TotalItemsCount != nil) != strings.Contains(body, `"total_items_count":0`) || fixture.calls != 1 || fixture.body.closed != 1 {
				t.Fatal("list empty/null/presence distinction lost")
			}
		})
	}
	for _, body := range []string{`{}`, `{"data":null}`, `{"data":{}}`, `{"data":{"items":[]},"config":null}`} {
		t.Run("combined "+body, func(t *testing.T) {
			service, fixture := newLocationTypeFixture("https://locations.invalid", "POST", locationListTestPath+"/combined", `{}`, body)
			got, err := service.GetLocationsCombined(&addressbook.LocationListRequest{})
			if err != nil || got == nil || (got.Data != nil) != strings.Contains(body, `"data":{`) || string(got.Raw) != body || fixture.calls != 1 || fixture.body.closed != 1 {
				t.Fatal("combined empty/null distinction lost")
			}
		})
	}
}

type locationListReadError struct{ err error }

func (r locationListReadError) Read([]byte) (int, error) { return 0, r.err }

func TestLocationListsErrors(t *testing.T) {
	for _, operation := range locationListOperations {
		for _, status := range []int{200, 201, 299, 302, 400, 500} {
			t.Run(fmt.Sprintf("%s/%d", operation.name, status), func(t *testing.T) {
				service, fixture := newLocationTypeFixture("https://locations.invalid", "POST", operation.path, `{}`, operation.valid)
				fixture.status = status
				err := operation.call(service, &addressbook.LocationListRequest{})
				if status < 300 {
					if err != nil {
						t.Fatal(err)
					}
				} else {
					var failure *addressbook.HTTPError
					if !errors.As(err, &failure) || !errors.Is(err, route4me.InvalidStatusCode) || failure.StatusCode != status || string(failure.Body) != operation.valid || strings.Contains(err.Error(), operation.valid) {
						t.Fatal("HTTP error metadata lost")
					}
				}
				if fixture.calls != 1 || fixture.body.closed != 1 {
					t.Fatal("request repeated or response not closed")
				}
			})
		}
		for _, body := range []string{"", "{", "null", "[]", "true", `"scalar"`, `{} trailing`, "\u00a0{}"} {
			t.Run(operation.name+" invalid "+body, func(t *testing.T) {
				service, fixture := newLocationTypeFixture("https://locations.invalid", "POST", operation.path, `{}`, body)
				if err := operation.call(service, &addressbook.LocationListRequest{}); err == nil || fixture.calls != 1 || fixture.body.closed != 1 {
					t.Fatal("invalid response accepted or body not closed")
				}
			})
		}
		for _, status := range []int{200, 500} {
			t.Run(fmt.Sprintf("%s/read/%d", operation.name, status), func(t *testing.T) {
				cause := errors.New("synthetic read failure")
				service, fixture := newLocationTypeFixture("https://locations.invalid", "POST", operation.path, `{}`, "")
				fixture.status = status
				fixture.body.Reader = io.MultiReader(strings.NewReader(operation.valid), locationListReadError{cause})
				err := operation.call(service, &addressbook.LocationListRequest{})
				if !errors.Is(err, cause) || errors.Is(err, route4me.InvalidStatusCode) || fixture.calls != 1 || fixture.body.closed != 1 {
					t.Fatal("partial read failure masked")
				}
			})
		}
		t.Run(operation.name+" transport", func(t *testing.T) {
			cause := errors.New("synthetic transport failure")
			service, fixture := newLocationTypeFixture("https://locations.invalid", "POST", operation.path, `{}`, "")
			fixture.err = cause
			err := operation.call(service, &addressbook.LocationListRequest{})
			if !errors.Is(err, cause) || strings.Contains(err.Error(), "api_key") || strings.Contains(err.Error(), "synthetic +&?key") || fixture.calls != 1 || fixture.body.closed != 0 {
				t.Fatal("transport cause or safe diagnostic lost")
			}
		})
	}
	t.Run("safe decode error", func(t *testing.T) {
		service, fixture := newLocationTypeFixture("https://locations.invalid", "POST", locationListTestPath, `{}`, `{"total_items_count":"synthetic-private-number"}`)
		got, err := service.GetLocationsList(&addressbook.LocationListRequest{})
		if got != nil || err == nil || errors.Unwrap(err) == nil || strings.Contains(err.Error(), "synthetic-private-number") || fixture.calls != 1 || fixture.body.closed != 1 {
			t.Fatal("decode error is not safe or cause lost")
		}
	})
	t.Run("combined decode type", func(t *testing.T) {
		service, fixture := newLocationTypeFixture("https://locations.invalid", "POST", locationListTestPath+"/combined", `{}`, `{"data":[]}`)
		got, err := service.GetLocationsCombined(&addressbook.LocationListRequest{})
		var cause *json.UnmarshalTypeError
		if got != nil || !errors.As(err, &cause) || fixture.calls != 1 || fixture.body.closed != 1 {
			t.Fatal("combined decoder error type lost")
		}
	})
}

func TestLocationListsValidation(t *testing.T) {
	for _, operation := range locationListOperations {
		for _, input := range []*addressbook.LocationListRequest{
			nil,
			{SelectedAreas: json.RawMessage(`{`)},
			{SelectedAreas: json.RawMessage("\u00a0{}")},
			{Filters: &addressbook.LocationListFilters{"search_query": json.RawMessage(`invalid`)}},
		} {
			service, fixture := newLocationTypeFixture("https://locations.invalid", "POST", operation.path, `{}`, operation.valid)
			if err := operation.call(service, input); err == nil || fixture.calls != 0 || fixture.body.closed != 0 {
				t.Fatal("invalid input reached transport")
			}
		}
	}
}

func ExampleV5Service_GetLocationsList() {
	service, fixture := newLocationTypeFixture("https://locations.invalid", "POST", locationListTestPath, `{"page":1,"per_page":5}`, `{"items":[{"address_id":9007199254740993}],"total_items_count":1}`)
	page, perPage := int64(1), int64(5)
	result, err := service.GetLocationsList(&addressbook.LocationListRequest{Page: &page, PerPage: &perPage})
	if err != nil {
		fmt.Println(err)
		return
	}
	if fixture.calls != 1 || fixture.body.closed != 1 {
		panic("unexpected synthetic request count or closure")
	}
	fmt.Println(string(result.Items[0]["address_id"]), result.TotalItemsCount)
	// Output: 9007199254740993 1
}

func ExampleV5Service_GetLocationsCombined() {
	service, fixture := newLocationTypeFixture("https://locations.invalid", "POST", locationListTestPath+"/combined", `{"filters":{"search_query":"synthetic"}}`, `{"data":{"items":[{"address_alias":"Synthetic location"}],"current_page_index":0,"total_items_count":1},"config":{"columns":[]}}`)
	filters := addressbook.LocationListFilters{"search_query": json.RawMessage(`"synthetic"`)}
	result, err := service.GetLocationsCombined(&addressbook.LocationListRequest{Filters: &filters})
	if err != nil {
		fmt.Println(err)
		return
	}
	if fixture.calls != 1 || fixture.body.closed != 1 {
		panic("unexpected synthetic request count or closure")
	}
	fmt.Println(len(result.Data.Items), result.Data.TotalItemsCount, string(result.Config))
	// Output: 1 1 {"columns":[]}
}
