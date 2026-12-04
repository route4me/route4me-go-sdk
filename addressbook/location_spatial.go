package addressbook

import (
	"encoding/json"
	"errors"
	"net/http"
)

const locationSpatialEndpoint = "/api/v5.0/address-book/locations/"

// LocationClusteringOptions contains the published optional clustering zoom.
// Nil omits zoom; a non-nil pointer preserves zero. No zoom bounds are inferred.
type LocationClusteringOptions struct {
	Zoom *int64 `json:"zoom,omitempty"`
}

// LocationClusteringRequest extends the shared location filters and paging
// fields. Nil Clustering omits it; an empty options object sends {}. A non-nil
// WithClusters sends true or false explicitly. No defaults are added.
type LocationClusteringRequest struct {
	LocationListRequest
	Clustering   *LocationClusteringOptions `json:"clustering,omitempty"`
	WithClusters *bool                      `json:"with_clusters,omitempty"`
}

// LocationHeatmapRequest extends the shared location request with an optional
// top-level zoom, distinct from the clustering request's nested zoom.
type LocationHeatmapRequest struct {
	LocationListRequest
	Zoom *int64 `json:"zoom,omitempty"`
}

// LocationTerritoriesRequest adds territory-specific pagination, search and
// sorting to the shared location request. Nil pointers omit fields; non-nil
// pointers preserve zero, empty strings and empty arrays. A pointer to a nil
// sorting slice sends null. The client does not select or fetch another page.
type LocationTerritoriesRequest struct {
	LocationListRequest
	TerritoriesPage        *int64      `json:"territories_page,omitempty"`
	TerritoriesPerPage     *int64      `json:"territories_per_page,omitempty"`
	TerritoriesSearchQuery *string     `json:"territories_search_query,omitempty"`
	TerritoriesOrderBy     *[][]string `json:"territories_order_by,omitempty"`
}

// LocationClusterBounds retains exact numeric bounds and absent/null fields.
type LocationClusterBounds struct {
	Top    *json.Number `json:"top"`
	Left   *json.Number `json:"left"`
	Bottom *json.Number `json:"bottom"`
	Right  *json.Number `json:"right"`
}

// LocationClusterData is the documented nested cluster geometry and count.
type LocationClusterData struct {
	Lat            *json.Number           `json:"lat"`
	Lng            *json.Number           `json:"lng"`
	BoundingBox    *LocationClusterBounds `json:"bounding_box"`
	LocationsCount *json.Number           `json:"locations_count"`
}

// LocationCluster retains the cluster wrapper instead of flattening it.
type LocationCluster struct {
	Cluster *LocationClusterData `json:"cluster"`
}

// LocationClusteringResult separates clusters from unclustered location rows.
// Raw retains the entire object, including unknown fields, without coercion.
type LocationClusteringResult struct {
	Clusters     []LocationCluster `json:"clusters"`
	Locations    []LocationFields  `json:"locations"`
	WithClusters *bool             `json:"with_clusters"`
	Raw          json.RawMessage   `json:"-"`
}

// LocationHeatmapResult retains the ordered numeric rows and their field names.
// The client does not infer row width, units or column meanings. Numeric values
// retain JSON precision and explicit null cells remain nil. Raw retains the
// complete response, including additional fields.
type LocationHeatmapResult struct {
	Data   [][]*json.Number `json:"data"`
	Fields []string         `json:"fields"`
	Raw    json.RawMessage  `json:"-"`
}

// LocationTerritory is a territory associated with the selected locations.
type LocationTerritory struct {
	ID             *string      `json:"territory_id"`
	Name           *string      `json:"territory_name"`
	Color          *string      `json:"territory_color"`
	MemberID       *json.Number `json:"member_id"`
	LocationsCount *json.Number `json:"locations_count"`
}

// LocationTerritorySubtotal describes a published subtotal label and field.
type LocationTerritorySubtotal struct {
	Label *string `json:"label"`
	Field *string `json:"field"`
}

// LocationTerritoriesResult retains one territory page and its metadata.
// Raw preserves unknown fields; pagination and sorting metadata are not acted on.
type LocationTerritoriesResult struct {
	Items            []LocationTerritory         `json:"items"`
	CurrentPageIndex *json.Number                `json:"current_page_index"`
	TotalItemsCount  *json.Number                `json:"total_items_count"`
	CurrentSorting   [][]string                  `json:"current_sorting"`
	Subtotals        []LocationTerritorySubtotal `json:"subtotals"`
	Raw              json.RawMessage             `json:"-"`
}

// GetLocationsClustering submits one POST to the address-book locations/clustering
// endpoint. Nil input is rejected; an empty request sends {}. The cited manager
// alias forwards to this POST and does not establish a separate GET operation.
func (s *V5Service) GetLocationsClustering(input *LocationClusteringRequest) (*LocationClusteringResult, error) {
	if input == nil {
		return nil, errors.New("addressbook: a location clustering request is required")
	}
	body, err := s.locationSpatialBody("clustering", input)
	if err != nil {
		return nil, err
	}
	var result *LocationClusteringResult
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, &locationSpatialError{cause: err}
	}
	if result == nil {
		return nil, errors.New("addressbook: expected a location clustering object")
	}
	result.Raw = body
	return result, nil
}

// GetLocationsHeatmap submits one POST to the address-book locations/heatmap
// endpoint and returns the numeric rows with their field labels unchanged.
// Nil input is rejected; an empty request sends {}. It does not compute a map.
func (s *V5Service) GetLocationsHeatmap(input *LocationHeatmapRequest) (*LocationHeatmapResult, error) {
	if input == nil {
		return nil, errors.New("addressbook: a location heatmap request is required")
	}
	body, err := s.locationSpatialBody("heatmap", input)
	if err != nil {
		return nil, err
	}
	var result *LocationHeatmapResult
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, &locationSpatialError{cause: err}
	}
	if result == nil {
		return nil, errors.New("addressbook: expected a location heatmap object")
	}
	result.Raw = body
	return result, nil
}

// GetLocationsTerritories submits one POST to the address-book locations/territories
// endpoint. It returns one territory page without fetching further pages or
// following redirects. Nil input is rejected; an empty request sends {}.
func (s *V5Service) GetLocationsTerritories(input *LocationTerritoriesRequest) (*LocationTerritoriesResult, error) {
	if input == nil {
		return nil, errors.New("addressbook: a location territories request is required")
	}
	body, err := s.locationSpatialBody("territories", input)
	if err != nil {
		return nil, err
	}
	var result *LocationTerritoriesResult
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, &locationSpatialError{cause: err}
	}
	if result == nil {
		return nil, errors.New("addressbook: expected a location territories object")
	}
	result.Raw = body
	return result, nil
}

type locationSpatialError struct{ cause error }

func (err *locationSpatialError) Error() string {
	return "addressbook: location spatial request failed"
}
func (err *locationSpatialError) Unwrap() error { return err.cause }
func (err *locationSpatialError) Timeout() bool {
	var timeout interface{ Timeout() bool }
	return errors.As(err.cause, &timeout) && timeout.Timeout()
}

// Reuse the existing location transport's api_key-only query, JSON body,
// configured client and timeout, refusal of redirects, and generic 2xx handling.
// Errors retain their causes without including request or response values in the
// ordinary message. No retries, endpoint probes or additional requests occur.
func (s *V5Service) locationSpatialBody(operation string, input interface{}) ([]byte, error) {
	body, err := s.locationTypeRequest(http.MethodPost, locationSpatialEndpoint+operation, input)
	if err != nil {
		return nil, &locationSpatialError{cause: err}
	}
	return body, nil
}
