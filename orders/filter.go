package orders

import (
	"errors"
	"net/http"
)

// FilterQuery contains v4 order filter criteria and optional pagination.
// A non-nil Limit or Offset sends its value even when zero. Limit zero requests
// all matching records. Pagination is sent in the URL, not the JSON body.
type FilterQuery struct {
	Limit  *uint32         `http:"limit" json:"-"`
	Offset *uint32         `http:"offset" json:"-"`
	Filter *FilterCriteria `json:"filter"`
}

// FilterCriteria contains the supported v4 order search fields. Nil pointers,
// empty slices and empty maps omit optional fields. Non-nil pointers preserve
// explicit empty query text and zero timestamps.
type FilterCriteria struct {
	Query                 *string           `json:"query,omitempty"`
	Display               Display           `json:"display,omitempty"`
	ScheduledFor          []string          `json:"scheduled_for_YYMMDD,omitempty"`
	TrackingNumbers       []string          `json:"tracking_numbers,omitempty"`
	CreatedTimestampStart *int64            `json:"created_timestamp_start,omitempty"`
	CreatedTimestampEnd   *int64            `json:"created_timestamp_end,omitempty"`
	Terms                 map[string]string `json:"terms,omitempty"`
	Statuses              []int             `json:"statuses,omitempty"`
}

// Filter searches orders using POST criteria and returns the matching page and
// total count. ScheduledFor accepts start and end dates in YYYY-MM-DD format;
// Terms accepts field/value pairs such as custom_data.delivery_type.
// Query and its Filter must be non-nil to distinguish filtering from creation
// on the shared v4 endpoint. An empty FilterCriteria sends an empty filter.
func (s *Service) Filter(query *FilterQuery) ([]Order, int, error) {
	if query == nil || query.Filter == nil {
		return nil, 0, errors.New("orders: filter criteria are required")
	}
	response := &getResponse{}
	if err := s.Client.Do(http.MethodPost, endpoint, query, response); err != nil {
		return nil, 0, err
	}
	return response.Results, response.Total, nil
}
