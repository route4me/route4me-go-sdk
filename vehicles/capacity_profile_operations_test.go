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

func capacityProfileResourceFixture(method, path string, query url.Values, body, response string) (*vehicles.V5Service, *v5VehicleFixture) {
	service, fixture := newV5VehicleFixture(method, "", query, body, response)
	fixture.path = "/modules/api/v5.0/vehicle-capacity-profiles" + path
	return service, fixture
}

func ExampleV5Service_CreateCapacityProfile() {
	// The fixture replaces the transport with an in-memory request validator.
	// For an account request, initialize vehicles.NewV5Service(apiKey).
	service, _ := capacityProfileResourceFixture(http.MethodPost, "", nil,
		`{"name":"Delivery van","max_items_number":90}`, `{"data":{"vehicle_capacity_profile_id":17,"name":"Delivery van","max_items_number":90}}`)
	name, items := "Delivery van", int64(90)
	profile, err := service.CreateCapacityProfile(&vehicles.CapacityProfileParams{Name: &name, MaxItemsNumber: &items})
	if err != nil {
		fmt.Println("Create capacity profile failed:", err)
		return
	}
	fmt.Println("Created profile:", profile.ID)
	// Output: Created profile: 17
}

func ExampleV5Service_GetCapacityProfile() {
	service, _ := capacityProfileResourceFixture(http.MethodGet, "/17", nil, "",
		`{"data":{"vehicle_capacity_profile_id":17,"name":"Delivery van","max_items_number":90}}`)
	profile, err := service.GetCapacityProfile(17)
	if err != nil {
		fmt.Println("Get capacity profile failed:", err)
		return
	}
	fmt.Println("Profile:", profile.ID)
	// Output: Profile: 17
}

func ExampleV5Service_ListCapacityProfiles() {
	// A list call returns one response; the caller chooses subsequent pages.
	service, _ := capacityProfileResourceFixture(http.MethodGet, "",
		url.Values{"page": []string{"1"}, "per_page": []string{"2"}, "filters": []string{`{"search_query":"van"}`}}, "",
		`{"data":[{"vehicle_capacity_profile_id":17,"name":"Delivery van"}],"links":{"next":null},"meta":{"current_page":1,"per_page":2,"total":1}}`)
	page, perPage, search := uint(1), uint(2), "van"
	result, err := service.ListCapacityProfiles(&vehicles.CapacityProfileQuery{Page: &page, PerPage: &perPage, SearchQuery: &search})
	if err != nil {
		fmt.Println("List capacity profiles failed:", err)
		return
	}
	for _, profile := range result.Data {
		fmt.Println("Profile:", profile.ID)
	}
	// Output: Profile: 17
}

func ExampleV5Service_DeleteCapacityProfile() {
	service, _ := capacityProfileResourceFixture(http.MethodDelete, "/17", nil, `{}`,
		`{"data":{"vehicle_capacity_profile_id":17,"deleted_at":"2026-01-03T00:00:00Z"}}`)
	profile, err := service.DeleteCapacityProfile(17)
	if err != nil {
		fmt.Println("Delete capacity profile failed:", err)
		return
	}
	fmt.Println("Deleted profile:", profile.ID)
	// Output: Deleted profile: 17
}

func TestV5CapacityProfileCreate(t *testing.T) {
	empty, zero, items, owner := "", 0.0, int64(0), int64(9007199254740993)
	input := &vehicles.CapacityProfileParams{
		RootMemberID: &owner, Name: &empty, MaxVolume: &zero, MaxWeight: &zero,
		MaxItemsNumber: &items, MaxRevenue: &zero, MaxVolumeUnit: &empty, MaxWeightUnit: &empty,
	}
	before, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	service, fixture := capacityProfileResourceFixture(http.MethodPost, "", nil,
		`{"root_member_id":9007199254740993,"name":"","max_volume":0,"max_weight":0,"max_items_number":0,"max_revenue":0,"max_volume_unit":"","max_weight_unit":""}`,
		`{"vehicle_capacity_profile_id":"9223372036854775807","root_member_id":9007199254740993,"name":"","max_volume":0,"max_weight":0,"max_items_number":0,"max_revenue":0,"max_volume_unit":"","max_weight_unit":""}`)
	profile, err := service.CreateCapacityProfile(input)
	if err != nil || profile == nil || profile.ID.String() != "9223372036854775807" || !reflect.DeepEqual(profile.CapacityProfileParams, *input) || fixture.calls != 1 {
		t.Fatalf("CreateCapacityProfile = %+v, %v; calls = %d", profile, err, fixture.calls)
	}
	after, err := json.Marshal(input)
	if err != nil || string(before) != string(after) {
		t.Fatal("create input was mutated")
	}
	service, fixture = capacityProfileResourceFixture(http.MethodPost, "", nil, `{}`, `{"data":{"vehicle_capacity_profile_id":17}}`)
	if profile, err = service.CreateCapacityProfile(&vehicles.CapacityProfileParams{}); err != nil || profile == nil || fixture.calls != 1 {
		t.Fatalf("empty fields = %v, %v; calls = %d", profile, err, fixture.calls)
	}
}

func TestV5CapacityProfileGetAndDelete(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodDelete} {
		t.Run(method, func(t *testing.T) {
			body := ""
			if method == http.MethodDelete {
				body = `{}`
			}
			service, fixture := capacityProfileResourceFixture(method, "/9223372036854775807", nil, body,
				`{"data":{"vehicle_capacity_profile_id":9223372036854775807,"max_weight_units":"kg","deleted_at":"2026-01-03T00:00:00Z"}}`)
			operation := service.GetCapacityProfile
			if method == http.MethodDelete {
				operation = service.DeleteCapacityProfile
			}
			profile, err := operation(9223372036854775807)
			if err != nil || profile == nil || profile.ID.String() != "9223372036854775807" || profile.MaxWeightUnit == nil || *profile.MaxWeightUnit != "kg" || profile.DeletedAt == nil || fixture.calls != 1 {
				t.Fatalf("%s = %v, %v; calls = %d", method, profile, err, fixture.calls)
			}
		})
	}
}

func TestV5CapacityProfileOperationInvalidInput(t *testing.T) {
	service, fixture := capacityProfileResourceFixture(http.MethodGet, "", nil, "", `{}`)
	if result, err := service.CreateCapacityProfile(nil); err == nil || result != nil {
		t.Error("accepted nil create fields")
	}
	for _, id := range []int64{0, -1} {
		if result, err := service.GetCapacityProfile(id); err == nil || result != nil {
			t.Errorf("accepted get ID %d", id)
		}
		if result, err := service.DeleteCapacityProfile(id); err == nil || result != nil {
			t.Errorf("accepted delete ID %d", id)
		}
	}
	if fixture.calls != 0 {
		t.Fatal("invalid input sent a request")
	}
}

func TestV5CapacityProfileList(t *testing.T) {
	merge, page, perPage, search := false, uint(0), uint(0), "van & \"large\""
	query := &vehicles.CapacityProfileQuery{
		MergePages: &merge, Page: &page, PerPage: &perPage, SearchQuery: &search,
		OrderBy: []vehicles.V5VehicleSort{{Field: "name", Direction: "asc"}, {Field: "max_weight", Direction: "desc"}},
	}
	before, err := json.Marshal(query)
	if err != nil {
		t.Fatal(err)
	}
	service, fixture := capacityProfileResourceFixture(http.MethodGet, "", url.Values{
		"merge_pages": []string{"false"}, "page": []string{"0"}, "per_page": []string{"0"},
		"filters":        []string{`{"search_query":"van \u0026 \"large\""}`},
		"order_by[0][0]": []string{"name"}, "order_by[0][1]": []string{"asc"},
		"order_by[1][0]": []string{"max_weight"}, "order_by[1][1]": []string{"desc"},
	}, "", `{"data":[{"vehicle_capacity_profile_id":"9223372036854775807","max_volume_units":"cu m"},{"data":{"vehicle_capacity_profile_id":17,"max_weight_unit":"kg","max_weight_units":"lb"}}],"links":{"first":"https://example.invalid/first","last":"https://example.invalid/last","prev":null,"pref":"https://example.invalid/previous","next":"https://example.invalid/next"},"meta":{"current_page":2,"from":3,"last_page":9,"path":"https://example.invalid/profiles","per_page":2,"to":4,"total":18}}`)
	result, err := service.ListCapacityProfiles(query)
	if err != nil || result == nil || len(result.Data) != 2 || fixture.calls != 1 {
		t.Fatalf("ListCapacityProfiles = %v, %v; calls = %d", result, err, fixture.calls)
	}
	if result.Data[0].ID.String() != "9223372036854775807" || result.Data[0].MaxVolumeUnit == nil || *result.Data[0].MaxVolumeUnit != "cu m" || result.Data[1].ID.String() != "17" || result.Data[1].MaxWeightUnit == nil || *result.Data[1].MaxWeightUnit != "kg" {
		t.Fatalf("list resource decoding lost fields: %+v", result.Data)
	}
	links, meta := result.Links, result.Meta
	if links == nil || links.First == nil || *links.First != "https://example.invalid/first" || links.Last == nil || *links.Last != "https://example.invalid/last" || links.Prev != nil || links.Pref == nil || *links.Pref != "https://example.invalid/previous" || links.Next == nil || *links.Next != "https://example.invalid/next" {
		t.Fatalf("list links lost: %+v", links)
	}
	if meta == nil || meta.CurrentPage == nil || *meta.CurrentPage != 2 || meta.From == nil || *meta.From != 3 || meta.LastPage == nil || *meta.LastPage != 9 || meta.Path != "https://example.invalid/profiles" || meta.PerPage == nil || *meta.PerPage != 2 || meta.To == nil || *meta.To != 4 || meta.Total == nil || *meta.Total != 18 {
		t.Fatalf("list metadata lost: %+v", meta)
	}
	after, err := json.Marshal(query)
	if err != nil || string(before) != string(after) {
		t.Fatal("list query was mutated")
	}
}

func TestV5CapacityProfileListDefaults(t *testing.T) {
	empty, merge := "", true
	for _, tc := range []struct {
		name     string
		input    *vehicles.CapacityProfileQuery
		query    url.Values
		response string
	}{
		{"nil query", nil, nil, `{"data":[]}`},
		{"empty query", &vehicles.CapacityProfileQuery{}, nil, `{"data":[],"links":null,"meta":null}`},
		{"empty search", &vehicles.CapacityProfileQuery{SearchQuery: &empty}, url.Values{"filters": []string{`{"search_query":""}`}}, `{"data":[]}`},
		{"merged pages", &vehicles.CapacityProfileQuery{MergePages: &merge}, url.Values{"merge_pages": []string{"true"}}, `{"data":[]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service, fixture := capacityProfileResourceFixture(http.MethodGet, "", tc.query, "", tc.response)
			result, err := service.ListCapacityProfiles(tc.input)
			if err != nil || result == nil || result.Data == nil || len(result.Data) != 0 || result.Links != nil || result.Meta != nil || fixture.calls != 1 {
				t.Fatalf("empty list = %+v, %v; calls = %d", result, err, fixture.calls)
			}
		})
	}
}

func TestV5CapacityProfileOperationErrors(t *testing.T) {
	transportError := errors.New("synthetic capacity operation failure")
	for _, operation := range []struct {
		name, method, path, body string
		run                      func(*vehicles.V5Service) (bool, error)
	}{
		{"create", http.MethodPost, "", `{}`, func(s *vehicles.V5Service) (bool, error) {
			r, err := s.CreateCapacityProfile(&vehicles.CapacityProfileParams{})
			return r != nil, err
		}},
		{"get", http.MethodGet, "/17", "", func(s *vehicles.V5Service) (bool, error) {
			r, err := s.GetCapacityProfile(17)
			return r != nil, err
		}},
		{"delete", http.MethodDelete, "/17", `{}`, func(s *vehicles.V5Service) (bool, error) {
			r, err := s.DeleteCapacityProfile(17)
			return r != nil, err
		}},
		{"list", http.MethodGet, "", "", func(s *vehicles.V5Service) (bool, error) {
			r, err := s.ListCapacityProfiles(nil)
			return r != nil, err
		}},
	} {
		t.Run(operation.name, func(t *testing.T) {
			for _, tc := range []struct {
				name, body  string
				status      int
				readFailure bool
			}{
				{"transport", "", 0, false},
				{"HTTP", `{"error":"synthetic rejection"}`, http.StatusBadRequest, false},
				{"created status", `{}`, http.StatusCreated, false},
				{"no content", "", http.StatusNoContent, false},
				{"JSON", `{`, http.StatusOK, false},
				{"null response", `null`, http.StatusOK, false},
				{"missing data", `{}`, http.StatusOK, false},
				{"null data", `{"data":null}`, http.StatusOK, false},
				{"wrong data", `{"data":"unexpected"}`, http.StatusOK, false},
				{"read", "", http.StatusOK, true},
				{"HTTP read", "", http.StatusBadGateway, true},
			} {
				t.Run(tc.name, func(t *testing.T) {
					service, fixture := capacityProfileResourceFixture(operation.method, operation.path, nil, operation.body, tc.body)
					fixture.status = tc.status
					body := &v5VehicleObservedBody{reader: strings.NewReader(tc.body)}
					fixture.responseBody = body
					if tc.readFailure {
						body.reader = v5VehicleReadFailure{}
					}
					if tc.name == "transport" {
						fixture.transportErr = transportError
					}
					present, err := operation.run(service)
					if err == nil || present || fixture.calls != 1 {
						t.Fatalf("unexpected result: present = %t, error = %v; calls = %d", present, err, fixture.calls)
					}
					if tc.name != "transport" && !body.closed {
						t.Fatal("response body was not closed")
					}
					switch {
					case tc.name == "transport":
						if !errors.Is(err, transportError) {
							t.Fatalf("transport error lost: %v", err)
						}
					case tc.readFailure:
						if !errors.Is(err, io.ErrUnexpectedEOF) {
							t.Fatalf("read error lost: %v", err)
						}
					case tc.status != http.StatusOK:
						var statusError *vehicles.HTTPError
						if !errors.Is(err, route4me.InvalidStatusCode) || !errors.As(err, &statusError) || statusError.StatusCode != tc.status || string(statusError.Body) != tc.body {
							t.Fatalf("HTTP status/body lost: %v", err)
						}
					case tc.name == "JSON":
						var syntaxError *json.SyntaxError
						if !errors.As(err, &syntaxError) {
							t.Fatalf("JSON error lost: %v", err)
						}
					}
				})
			}
		})
	}
}

func TestV5CapacityProfileListMalformedEntries(t *testing.T) {
	for _, response := range []string{
		`{"data":{}}`, `{"data":[null]}`, `{"data":[{}]}`,
		`{"data":[{"data":null}]}`, `{"data":[{"vehicle_capacity_profile_id":"invalid"}]}`,
		`{"data":[{"vehicle_capacity_profile_id":17}],"meta":{"total":"invalid"}}`,
	} {
		service, fixture := capacityProfileResourceFixture(http.MethodGet, "", nil, "", response)
		if result, err := service.ListCapacityProfiles(nil); err == nil || result != nil || fixture.calls != 1 {
			t.Fatalf("accepted malformed list: %s; result = %v; error = %v", response, result, err)
		}
	}
}
