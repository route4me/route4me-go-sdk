package orders

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"
)

// GroupQuery supplies the required filter arrays for grouped-order retrieval.
// Each scheduled date must use YYYY-MM-DD. Values are not sorted or deduplicated,
// and the SDK imposes no date-count or ordering rule beyond the reference client.
// Nil arrays are sent as empty arrays; the caller's query is not changed.
type GroupQuery struct {
	ScheduledForRange []string `json:"scheduled_for_range"`
	Statuses          []int64  `json:"statuses"`
}

// GetOrderGroups reads data.items from POST /orders/aggregation/combined.
// Raw rows preserve group identifiers, counts and other fields whose full
// schema is not specified by the reference SDK. No profile assignment occurs.
// Missing/null data or items returns nil; an empty items array stays non-nil.
func (s *V5Service) GetOrderGroups(query *GroupQuery) ([]json.RawMessage, error) {
	if query == nil {
		return nil, errors.New("orders: group filters are required")
	}
	filters := *query
	for _, date := range filters.ScheduledForRange {
		if _, err := time.Parse("2006-01-02", date); err != nil {
			return nil, errors.New("orders: scheduled dates must use YYYY-MM-DD")
		}
	}
	if filters.ScheduledForRange == nil {
		filters.ScheduledForRange = []string{}
	}
	if filters.Statuses == nil {
		filters.Statuses = []int64{}
	}
	request := &struct {
		Filters *GroupQuery `json:"filters"`
	}{Filters: &filters}
	var response *struct {
		Data *struct {
			Items []json.RawMessage `json:"items"`
		} `json:"data"`
	}
	if err := s.Client.Do(http.MethodPost, "/api/v5.0/orders/aggregation/combined", request, &response); err != nil {
		return nil, err
	}
	if response == nil {
		return nil, errors.New("orders: expected a grouped-order response object")
	}
	if response.Data == nil {
		return nil, nil
	}
	return response.Data.Items, nil
}
