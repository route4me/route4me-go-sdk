package addressbook

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/route4me/route4me-go-sdk"
)

// V5BaseURL is the published API v5 address-book host.
const V5BaseURL = "https://wh.route4me.com/modules"

const v5AddressesEndpoint = "/api/v5.0/address-book/addresses"

// V5Service provides API v5 address-book operations, separate from legacy Service.
type V5Service struct {
	Client *route4me.Client
}

// NewV5Service uses the published v5 host and default timeout.
func NewV5Service(apiKey string) *V5Service {
	return NewV5ServiceWithOptions(apiKey, route4me.DefaultTimeout, V5BaseURL)
}

// NewV5ServiceWithOptions uses the supplied timeout and base URL.
func NewV5ServiceWithOptions(apiKey string, timeout time.Duration, baseURL string) *V5Service {
	return &V5Service{Client: route4me.NewClientWithOptions(apiKey, timeout, baseURL)}
}

// BoundingBox optionally limits an area operation. A non-nil box sends all four
// coordinates, including zero values, without query-string decimal rounding.
type BoundingBox struct {
	Top    float64 `json:"top"`
	Left   float64 `json:"left"`
	Bottom float64 `json:"bottom"`
	Right  float64 `json:"right"`
}

// SelectedArea describes a circle, polygon or rect. Value is the corresponding
// JSON object: circle uses center {lat,lng} and distance; polygon uses points;
// rect uses top_left and bottom_right. Coordinate arrays retain their API order.
type SelectedArea struct {
	Type  string          `json:"type"`
	Value json.RawMessage `json:"value"`
}

// AreaFilter selects address-book contacts inside one or more areas. Query and
// BoundingBox are optional; SelectedAreas is required for DeleteByAreas.
type AreaFilter struct {
	Query         string         `json:"query,omitempty"`
	BoundingBox   *BoundingBox   `json:"bounding_box,omitempty"`
	SelectedAreas []SelectedArea `json:"selected_areas"`
}

// DeletionResult distinguishes an immediate response from an accepted job.
// Status is the JSON status field for HTTP 200, including an explicit false.
// HTTP 202 means queued, not completed; Status remains nil. Location and JobID
// preserve the Location and X-job-id headers. Body retains the received bytes.
type DeletionResult struct {
	StatusCode int
	Status     *bool
	Location   string
	JobID      string
	Body       []byte
}

// HTTPError retains an unexpected v5 address-book response for caller inspection.
type HTTPError struct {
	StatusCode int
	Body       []byte
}

func (err *HTTPError) Error() string {
	return fmt.Sprintf("addressbook: HTTP status %d", err.StatusCode)
}
func (err *HTTPError) Unwrap() error { return route4me.InvalidStatusCode }

func (s *V5Service) deleteRequest(path string, input interface{}, immediate bool) (*DeletionResult, error) {
	body, status, headers, err := s.Client.DoNoDecodeWithHeaders(http.MethodDelete, path, input)
	if err != nil && err != route4me.InvalidStatusCode {
		return nil, err
	}
	if status != http.StatusAccepted && !(immediate && status == http.StatusOK) {
		return nil, &HTTPError{StatusCode: status, Body: body}
	}
	result := &DeletionResult{
		StatusCode: status, Location: headers.Get("Location"), JobID: headers.Get("X-job-id"), Body: body,
	}
	if status == http.StatusOK {
		var response struct {
			Status *bool `json:"status"`
		}
		if err := json.Unmarshal(body, &response); err != nil {
			return nil, err
		}
		result.Status = response.Status
	}
	return result, nil
}

// DeleteByIDs deletes the selected numeric contact IDs. It returns either an
// immediate HTTP 200 status or an HTTP 202 job acknowledgement. It does not poll
// or fetch the queued job's Location. At least one ID is required.
func (s *V5Service) DeleteByIDs(ids []int64) (*DeletionResult, error) {
	if len(ids) == 0 {
		return nil, errors.New("addressbook: at least one address ID is required")
	}
	request := &struct {
		AddressIDs []int64 `json:"address_ids"`
	}{AddressIDs: ids}
	return s.deleteRequest(v5AddressesEndpoint+"/delete", request, true)
}

// DeleteByAreas queues deletion of contacts selected by an area filter. A
// successful HTTP 202 response acknowledges the job; it does not confirm that
// contacts have been removed. This method does not poll or fetch its Location.
func (s *V5Service) DeleteByAreas(filter *AreaFilter) (*DeletionResult, error) {
	if filter == nil || len(filter.SelectedAreas) == 0 {
		return nil, errors.New("addressbook: at least one selected area is required")
	}
	request := &struct {
		Filter *AreaFilter `json:"filter"`
	}{Filter: filter}
	return s.deleteRequest(v5AddressesEndpoint+"/delete-by-areas", request, false)
}
