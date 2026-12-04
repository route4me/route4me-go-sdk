package addressbook_test

import (
	"context"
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

const locationSpatialTestPath = "/api/v5.0/address-book/locations/"

var locationSpatialOperations = []struct {
	name, valid string
	input       func(addressbook.LocationListRequest) interface{}
	nilInput    interface{}
	call        func(*addressbook.V5Service, interface{}) error
}{
	{"clustering", `{"clusters":[],"locations":[],"with_clusters":false}`, func(base addressbook.LocationListRequest) interface{} {
		return &addressbook.LocationClusteringRequest{LocationListRequest: base}
	}, (*addressbook.LocationClusteringRequest)(nil), func(s *addressbook.V5Service, input interface{}) error {
		_, err := s.GetLocationsClustering(input.(*addressbook.LocationClusteringRequest))
		return err
	}},
	{"heatmap", `{"data":[],"fields":[]}`, func(base addressbook.LocationListRequest) interface{} {
		return &addressbook.LocationHeatmapRequest{LocationListRequest: base}
	}, (*addressbook.LocationHeatmapRequest)(nil), func(s *addressbook.V5Service, input interface{}) error {
		_, err := s.GetLocationsHeatmap(input.(*addressbook.LocationHeatmapRequest))
		return err
	}},
	{"territories", `{"items":[],"current_page_index":0,"total_items_count":0}`, func(base addressbook.LocationListRequest) interface{} {
		return &addressbook.LocationTerritoriesRequest{LocationListRequest: base}
	}, (*addressbook.LocationTerritoriesRequest)(nil), func(s *addressbook.V5Service, input interface{}) error {
		_, err := s.GetLocationsTerritories(input.(*addressbook.LocationTerritoriesRequest))
		return err
	}},
}

func TestLocationSpatialRequests(t *testing.T) {
	for _, operation := range locationSpatialOperations {
		for _, baseURL := range []string{"", "https://locations.invalid/prefix"} {
			t.Run(operation.name+baseURL, func(t *testing.T) {
				service, fixture := newLocationTypeFixture(baseURL, "POST", locationSpatialTestPath+operation.name, `{}`, operation.valid)
				client := service.Client.Client
				redirects := 0
				client.CheckRedirect = func(*http.Request, []*http.Request) error { redirects++; return nil }
				policy := reflect.ValueOf(client.CheckRedirect).Pointer()
				if err := operation.call(service, operation.input(addressbook.LocationListRequest{})); err != nil || fixture.calls != 1 || fixture.body.closed != 1 {
					t.Fatalf("spatial request failed: %v", err)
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
		t.Run(operation.name+" inherited fields", func(t *testing.T) {
			filters := addressbook.LocationListFilters{"address_id": json.RawMessage(`[184467440737095516160,0]`), "is_external": json.RawMessage(`[false]`)}
			zero, empty := int64(0), ""
			sorting := [][]string{{"address_id", "desc"}, {"address_alias", "asc"}}
			fields := []string{"address_id", "lat"}
			input := operation.input(addressbook.LocationListRequest{Filters: &filters, SelectedAreas: json.RawMessage(`null`), OrderBy: &sorting, Page: &zero, PerPage: &zero, GroupBy: &empty, SelectedFields: &fields})
			before, err := json.Marshal(input)
			if err != nil {
				t.Fatal(err)
			}
			payload := `{"filters":{"address_id":[184467440737095516160,0],"is_external":[false]},"selected_areas":null,"order_by":[["address_id","desc"],["address_alias","asc"]],"page":0,"per_page":0,"group_by":"","selected_fields":["address_id","lat"]}`
			service, fixture := newLocationTypeFixture("https://locations.invalid", "POST", locationSpatialTestPath+operation.name, payload, operation.valid)
			if err := operation.call(service, input); err != nil || fixture.calls != 1 || fixture.body.closed != 1 {
				t.Fatalf("inherited fields failed: %v", err)
			}
			after, err := json.Marshal(input)
			if err != nil || string(before) != string(after) {
				t.Fatal("caller request changed")
			}
		})
	}
	t.Run("clustering explicit zero false", func(t *testing.T) {
		zero, no := int64(0), false
		input := &addressbook.LocationClusteringRequest{Clustering: &addressbook.LocationClusteringOptions{Zoom: &zero}, WithClusters: &no}
		service, fixture := newLocationTypeFixture("https://locations.invalid", "POST", locationSpatialTestPath+"clustering", `{"clustering":{"zoom":0},"with_clusters":false}`, `{}`)
		if _, err := service.GetLocationsClustering(input); err != nil || fixture.calls != 1 || fixture.body.closed != 1 || *input.Clustering.Zoom != 0 || *input.WithClusters {
			t.Fatal("clustering presence or input ownership changed")
		}
	})
	t.Run("clustering empty options", func(t *testing.T) {
		service, fixture := newLocationTypeFixture("https://locations.invalid", "POST", locationSpatialTestPath+"clustering", `{"clustering":{}}`, `{}`)
		if _, err := service.GetLocationsClustering(&addressbook.LocationClusteringRequest{Clustering: &addressbook.LocationClusteringOptions{}}); err != nil || fixture.calls != 1 || fixture.body.closed != 1 {
			t.Fatal("empty clustering object changed")
		}
	})
	t.Run("heatmap top-level zoom", func(t *testing.T) {
		zero := int64(0)
		service, fixture := newLocationTypeFixture("https://locations.invalid", "POST", locationSpatialTestPath+"heatmap", `{"zoom":0}`, `{}`)
		if _, err := service.GetLocationsHeatmap(&addressbook.LocationHeatmapRequest{Zoom: &zero}); err != nil || fixture.calls != 1 || fixture.body.closed != 1 {
			t.Fatal("heatmap zoom changed")
		}
	})
	t.Run("territory-specific options", func(t *testing.T) {
		page, zero, empty := int64(7), int64(0), ""
		sorting := [][]string{{"territory_name", "desc"}, {"territory_id", "asc"}}
		input := &addressbook.LocationTerritoriesRequest{LocationListRequest: addressbook.LocationListRequest{Page: &page}, TerritoriesPage: &zero, TerritoriesPerPage: &zero, TerritoriesSearchQuery: &empty, TerritoriesOrderBy: &sorting}
		service, fixture := newLocationTypeFixture("https://locations.invalid", "POST", locationSpatialTestPath+"territories", `{"page":7,"territories_page":0,"territories_per_page":0,"territories_search_query":"","territories_order_by":[["territory_name","desc"],["territory_id","asc"]]}`, `{}`)
		if _, err := service.GetLocationsTerritories(input); err != nil || fixture.calls != 1 || fixture.body.closed != 1 || len(sorting) != 2 || sorting[0][0] != "territory_name" {
			t.Fatal("territory options or sorting order changed")
		}
	})
	for _, tc := range []struct {
		name, payload string
		sorting       *[][]string
	}{
		{"empty", `{"territories_order_by":[]}`, &[][]string{}},
		{"null", `{"territories_order_by":null}`, new([][]string)},
	} {
		t.Run("territory sorting "+tc.name, func(t *testing.T) {
			service, fixture := newLocationTypeFixture("https://locations.invalid", "POST", locationSpatialTestPath+"territories", tc.payload, `{}`)
			if _, err := service.GetLocationsTerritories(&addressbook.LocationTerritoriesRequest{TerritoriesOrderBy: tc.sorting}); err != nil || fixture.calls != 1 || fixture.body.closed != 1 {
				t.Fatal("territory sorting presence changed")
			}
		})
	}
}

func TestLocationSpatialResponses(t *testing.T) {
	t.Run("clusters", func(t *testing.T) {
		body := `{"clusters":[{"cluster":{"lat":1.1234567890123456789,"lng":0,"bounding_box":{"top":0,"left":null,"bottom":-1.1234567890123456789,"right":2},"locations_count":184467440737095516160},"future_cluster":true},{"cluster":null}],"locations":[{"address_id":9007199254740993,"address_alias":null,"future":{"value":false}},{"address_id":0}],"with_clusters":false,"future_root":[]}`
		service, fixture := newLocationTypeFixture("https://locations.invalid", "POST", locationSpatialTestPath+"clustering", `{}`, body)
		got, err := service.GetLocationsClustering(&addressbook.LocationClusteringRequest{})
		if err != nil || got == nil || len(got.Clusters) != 2 || got.Clusters[0].Cluster == nil || len(got.Locations) != 2 {
			t.Fatal("clustering response failed")
		}
		cluster := got.Clusters[0].Cluster
		if cluster.Lat.String() != "1.1234567890123456789" || cluster.Lng.String() != "0" || cluster.BoundingBox.Top.String() != "0" || cluster.BoundingBox.Left != nil || cluster.BoundingBox.Bottom.String() != "-1.1234567890123456789" || cluster.LocationsCount.String() != "184467440737095516160" || got.Clusters[1].Cluster != nil || string(got.Locations[0]["address_id"]) != "9007199254740993" || string(got.Locations[1]["address_id"]) != "0" || string(got.Locations[0]["future"]) != `{"value":false}` || got.WithClusters == nil || *got.WithClusters || string(got.Raw) != body || fixture.calls != 1 || fixture.body.closed != 1 {
			t.Fatal("cluster precision, shape, order or presence changed")
		}
		got.Raw[0] = '['
		if string(got.Locations[0]["address_id"]) != "9007199254740993" || cluster.Lat.String() != "1.1234567890123456789" {
			t.Fatal("decoded values alias raw storage")
		}
	})
	t.Run("heatmap", func(t *testing.T) {
		body := `{"data":[[1.1234567890123456789,0],[],null,[null,184467440737095516160]],"fields":["synthetic_first","synthetic_second"],"future":{"value":false}}`
		service, fixture := newLocationTypeFixture("https://locations.invalid", "POST", locationSpatialTestPath+"heatmap", `{}`, body)
		got, err := service.GetLocationsHeatmap(&addressbook.LocationHeatmapRequest{})
		if err != nil || got == nil || len(got.Data) != 4 || len(got.Fields) != 2 || got.Fields[0] != "synthetic_first" || got.Data[0][0].String() != "1.1234567890123456789" || got.Data[0][1].String() != "0" || got.Data[1] == nil || len(got.Data[1]) != 0 || got.Data[2] != nil || got.Data[3][0] != nil || got.Data[3][1].String() != "184467440737095516160" || string(got.Raw) != body || fixture.calls != 1 || fixture.body.closed != 1 {
			t.Fatal("heatmap precision, row shape or field order changed")
		}
	})
	t.Run("territories", func(t *testing.T) {
		body := `{"items":[{"territory_id":"synthetic-first","territory_name":"","territory_color":null,"member_id":184467440737095516160,"locations_count":0,"future":true},{"territory_id":"synthetic-second"}],"current_page_index":0,"total_items_count":9007199254740993,"current_sorting":[["territory_name","desc"],["territory_id","asc"]],"subtotals":[{"label":"Synthetic total","field":"locations_count"},{"label":null}],"future_page":{}}`
		service, fixture := newLocationTypeFixture("https://locations.invalid", "POST", locationSpatialTestPath+"territories", `{}`, body)
		got, err := service.GetLocationsTerritories(&addressbook.LocationTerritoriesRequest{})
		if err != nil || got == nil || len(got.Items) != 2 || *got.Items[0].ID != "synthetic-first" || *got.Items[1].ID != "synthetic-second" || *got.Items[0].Name != "" || got.Items[0].Color != nil || got.Items[0].MemberID.String() != "184467440737095516160" || got.Items[0].LocationsCount.String() != "0" || got.CurrentPageIndex.String() != "0" || got.TotalItemsCount.String() != "9007199254740993" || len(got.CurrentSorting) != 2 || got.CurrentSorting[0][0] != "territory_name" || len(got.Subtotals) != 2 || *got.Subtotals[0].Field != "locations_count" || got.Subtotals[1].Label != nil || string(got.Raw) != body || fixture.calls != 1 || fixture.body.closed != 1 {
			t.Fatal("territory metadata, precision or order changed")
		}
	})
	for _, empty := range []bool{false, true} {
		t.Run(fmt.Sprintf("empty arrays %t", empty), func(t *testing.T) {
			value := "null"
			if empty {
				value = "[]"
			}
			service, fixture := newLocationTypeFixture("https://locations.invalid", "POST", locationSpatialTestPath+"clustering", `{}`, `{"clusters":`+value+`,"locations":`+value+`}`)
			clusters, err := service.GetLocationsClustering(&addressbook.LocationClusteringRequest{})
			if err != nil || (clusters.Clusters != nil) != empty || (clusters.Locations != nil) != empty || clusters.WithClusters != nil || fixture.calls != 1 || fixture.body.closed != 1 {
				t.Fatal("cluster empty/null distinction lost")
			}
			service, fixture = newLocationTypeFixture("https://locations.invalid", "POST", locationSpatialTestPath+"heatmap", `{}`, `{"data":`+value+`,"fields":`+value+`}`)
			heatmap, err := service.GetLocationsHeatmap(&addressbook.LocationHeatmapRequest{})
			if err != nil || (heatmap.Data != nil) != empty || (heatmap.Fields != nil) != empty || fixture.calls != 1 || fixture.body.closed != 1 {
				t.Fatal("heatmap empty/null distinction lost")
			}
			service, fixture = newLocationTypeFixture("https://locations.invalid", "POST", locationSpatialTestPath+"territories", `{}`, `{"items":`+value+`,"current_sorting":`+value+`,"subtotals":`+value+`,"total_items_count":null}`)
			territories, err := service.GetLocationsTerritories(&addressbook.LocationTerritoriesRequest{})
			if err != nil || (territories.Items != nil) != empty || (territories.CurrentSorting != nil) != empty || (territories.Subtotals != nil) != empty || territories.TotalItemsCount != nil || fixture.calls != 1 || fixture.body.closed != 1 {
				t.Fatal("territory empty/null distinction lost")
			}
		})
	}
}

func TestLocationSpatialErrors(t *testing.T) {
	for _, operation := range locationSpatialOperations {
		for _, status := range []int{200, 201, 299, 302, 400, 500} {
			t.Run(fmt.Sprintf("%s/%d", operation.name, status), func(t *testing.T) {
				service, fixture := newLocationTypeFixture("https://locations.invalid", "POST", locationSpatialTestPath+operation.name, `{}`, operation.valid)
				fixture.status = status
				err := operation.call(service, operation.input(addressbook.LocationListRequest{}))
				if status < 300 {
					if err != nil {
						t.Fatal(err)
					}
				} else {
					var failure *addressbook.HTTPError
					if !errors.As(err, &failure) || !errors.Is(err, route4me.InvalidStatusCode) || failure.StatusCode != status || string(failure.Body) != operation.valid || strings.Contains(err.Error(), operation.valid) {
						t.Fatal("HTTP status, body or safe error cause lost")
					}
				}
				if fixture.calls != 1 || fixture.body.closed != 1 {
					t.Fatal("unexpected follow-up or unclosed response")
				}
			})
		}
		for _, body := range []string{"", "{", "null", "[]", "true", `"scalar"`, `{} trailing`, "\u00a0{}"} {
			t.Run(operation.name+" invalid "+body, func(t *testing.T) {
				service, fixture := newLocationTypeFixture("https://locations.invalid", "POST", locationSpatialTestPath+operation.name, `{}`, body)
				if err := operation.call(service, operation.input(addressbook.LocationListRequest{})); err == nil || fixture.calls != 1 || fixture.body.closed != 1 {
					t.Fatal("invalid response accepted or not closed")
				}
			})
		}
		for _, status := range []int{200, 500} {
			t.Run(fmt.Sprintf("%s/read/%d", operation.name, status), func(t *testing.T) {
				cause := errors.New("synthetic read error")
				service, fixture := newLocationTypeFixture("https://locations.invalid", "POST", locationSpatialTestPath+operation.name, `{}`, "")
				fixture.status = status
				fixture.body.Reader = io.MultiReader(strings.NewReader(operation.valid), locationListReadError{cause})
				err := operation.call(service, operation.input(addressbook.LocationListRequest{}))
				if !errors.Is(err, cause) || errors.Is(err, route4me.InvalidStatusCode) || fixture.calls != 1 || fixture.body.closed != 1 {
					t.Fatal("partial read error masked")
				}
			})
		}
		t.Run(operation.name+" timeout", func(t *testing.T) {
			service, fixture := newLocationTypeFixture("https://locations.invalid", "POST", locationSpatialTestPath+operation.name, `{}`, "")
			fixture.err = context.DeadlineExceeded
			err := operation.call(service, operation.input(addressbook.LocationListRequest{}))
			var timeout interface{ Timeout() bool }
			if !errors.Is(err, context.DeadlineExceeded) || !errors.As(err, &timeout) || !timeout.Timeout() || strings.Contains(err.Error(), "api_key") || strings.Contains(err.Error(), "synthetic +&?key") || fixture.calls != 1 || fixture.body.closed != 0 {
				t.Fatal("timeout or safe cause lost")
			}
		})
	}
	t.Run("nested shape", func(t *testing.T) {
		service, fixture := newLocationTypeFixture("https://locations.invalid", "POST", locationSpatialTestPath+"clustering", `{}`, `{"clusters":{}}`)
		got, err := service.GetLocationsClustering(&addressbook.LocationClusteringRequest{})
		var cause *json.UnmarshalTypeError
		if got != nil || !errors.As(err, &cause) || fixture.calls != 1 || fixture.body.closed != 1 {
			t.Fatal("nested shape error lost")
		}
	})
	t.Run("safe numeric decoding", func(t *testing.T) {
		service, fixture := newLocationTypeFixture("https://locations.invalid", "POST", locationSpatialTestPath+"heatmap", `{}`, `{"data":[["synthetic-private-number"]]}`)
		got, err := service.GetLocationsHeatmap(&addressbook.LocationHeatmapRequest{})
		if got != nil || err == nil || errors.Unwrap(err) == nil || strings.Contains(err.Error(), "synthetic-private-number") || fixture.calls != 1 || fixture.body.closed != 1 {
			t.Fatal("numeric decoding error not preserved safely")
		}
	})
}

func TestLocationSpatialValidation(t *testing.T) {
	for _, operation := range locationSpatialOperations {
		for _, input := range []interface{}{
			operation.nilInput,
			operation.input(addressbook.LocationListRequest{SelectedAreas: json.RawMessage(`{`)}),
			operation.input(addressbook.LocationListRequest{SelectedAreas: json.RawMessage("\u00a0{}")}),
			operation.input(addressbook.LocationListRequest{Filters: &addressbook.LocationListFilters{"search_query": json.RawMessage(`invalid`)}}),
		} {
			service, fixture := newLocationTypeFixture("https://locations.invalid", "POST", locationSpatialTestPath+operation.name, `{}`, operation.valid)
			if err := operation.call(service, input); err == nil || fixture.calls != 0 || fixture.body.closed != 0 {
				t.Fatal("invalid input reached transport")
			}
		}
	}
}

func ExampleV5Service_GetLocationsClustering() {
	service, fixture := newLocationTypeFixture("https://locations.invalid", "POST", locationSpatialTestPath+"clustering", `{"clustering":{"zoom":0},"with_clusters":false}`, `{"clusters":[],"locations":[{"address_id":9007199254740993}],"with_clusters":false}`)
	zoom, withClusters := int64(0), false
	result, err := service.GetLocationsClustering(&addressbook.LocationClusteringRequest{Clustering: &addressbook.LocationClusteringOptions{Zoom: &zoom}, WithClusters: &withClusters})
	if err != nil {
		fmt.Println(err)
		return
	}
	if fixture.calls != 1 || fixture.body.closed != 1 {
		panic("unexpected synthetic request count or closure")
	}
	fmt.Println(len(result.Clusters), string(result.Locations[0]["address_id"]), *result.WithClusters)
	// Output: 0 9007199254740993 false
}

func ExampleV5Service_GetLocationsHeatmap() {
	service, fixture := newLocationTypeFixture("https://locations.invalid", "POST", locationSpatialTestPath+"heatmap", `{"zoom":0}`, `{"data":[[1.1234567890123456789,0]],"fields":["synthetic_first","synthetic_second"]}`)
	zoom := int64(0)
	result, err := service.GetLocationsHeatmap(&addressbook.LocationHeatmapRequest{Zoom: &zoom})
	if err != nil {
		fmt.Println(err)
		return
	}
	if fixture.calls != 1 || fixture.body.closed != 1 {
		panic("unexpected synthetic request count or closure")
	}
	fmt.Println(result.Fields[0], result.Data[0][0])
	// Output: synthetic_first 1.1234567890123456789
}

func ExampleV5Service_GetLocationsTerritories() {
	service, fixture := newLocationTypeFixture("https://locations.invalid", "POST", locationSpatialTestPath+"territories", `{"territories_page":1,"territories_per_page":5}`, `{"items":[{"territory_id":"synthetic-territory","locations_count":9007199254740993}],"current_page_index":0,"total_items_count":1}`)
	page, perPage := int64(1), int64(5)
	result, err := service.GetLocationsTerritories(&addressbook.LocationTerritoriesRequest{TerritoriesPage: &page, TerritoriesPerPage: &perPage})
	if err != nil {
		fmt.Println(err)
		return
	}
	if fixture.calls != 1 || fixture.body.closed != 1 {
		panic("unexpected synthetic request count or closure")
	}
	fmt.Println(*result.Items[0].ID, result.Items[0].LocationsCount, result.TotalItemsCount)
	// Output: synthetic-territory 9007199254740993 1
}
