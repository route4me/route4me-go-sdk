package addressbook

import (
	"encoding/json"
	"errors"
	"net/http"
)

// V5ClusteringQuery filters a GET cluster lookup. Display accepts all, routed
// or unrouted. Nil fields are omitted; non-nil empty strings are sent as given.
type V5ClusteringQuery struct {
	Display *string `http:"display"`
	Query   *string `http:"query"`
}

// V5ClusteringOptions selects the geohash precision. The documented range is
// 1 through 12, with a server default of 5. Nil leaves that default unchanged.
type V5ClusteringOptions struct {
	Precision *int `json:"precision,omitempty"`
}

// V5ClusteringRequest selects clusters with JSON filters. Filter is the API's
// filter object: query, selected_areas, bounding_box, center, distance, display,
// assigned_member_id and is_assigned. Raw JSON keeps explicit false/zero values
// and coordinate precision without converting through float64.
type V5ClusteringRequest struct {
	Clustering *V5ClusteringOptions `json:"clustering,omitempty"`
	Filter     json.RawMessage      `json:"filter,omitempty"`
}

// V5ClusterGeometry preserves the cluster geohash and exact numeric geometry.
// BoundingBox retains the returned coordinate-array order and dimensions.
type V5ClusterGeometry struct {
	Geohash     string          `json:"geohash"`
	Latitude    *json.Number    `json:"lat"`
	Longitude   *json.Number    `json:"lng"`
	BoundingBox [][]json.Number `json:"bbox"`
}

// V5AddressCluster supports both published response forms: the schema puts
// geometry directly on each item, while the reference SDK nests it in Cluster.
// Neither representation is flattened or copied over the other. AddressCount
// is shared by both forms; nil is missing/null, separately from an explicit 0.
type V5AddressCluster struct {
	V5ClusterGeometry
	Cluster      *V5ClusterGeometry `json:"cluster"`
	AddressCount *json.Number       `json:"address_count"`
}

// V5ClusteringResult retains the clusters in response order and the optional
// exact total. Empty cluster arrays remain distinct from absent/null arrays.
type V5ClusteringResult struct {
	Clusters []V5AddressCluster `json:"clusters"`
	Total    *json.Number       `json:"total"`
}

func (s *V5Service) contactClusters(method string, input interface{}) (*V5ClusteringResult, error) {
	body, err := s.contactRequest(method, v5AddressesEndpoint+"/index/clustering", input)
	if err != nil {
		return nil, err
	}
	var result *V5ClusteringResult
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, err
	}
	if result == nil {
		return nil, errors.New("addressbook: expected a clustering response object")
	}
	return result, nil
}

// GetClusters retrieves one cluster response with optional display/text query
// filters. It makes one GET request without following pages or modifying data.
func (s *V5Service) GetClusters(query *V5ClusteringQuery) (*V5ClusteringResult, error) {
	return s.contactClusters(http.MethodGet, query)
}

// GetClustersByFilter posts clustering options and structured filters to the
// same cluster endpoint. A nil request sends an empty JSON object. Defaults are
// left to the API, and the supplied request and filter bytes are not modified.
func (s *V5Service) GetClustersByFilter(request *V5ClusteringRequest) (*V5ClusteringResult, error) {
	if request == nil {
		request = &V5ClusteringRequest{}
	}
	return s.contactClusters(http.MethodPost, request)
}
