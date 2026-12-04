package addressbook

import (
	"errors"
	"net/http"

	"github.com/route4me/route4me-go-sdk"
)

// AreaUpdateResult preserves the response to an area-based update. HTTP 202
// acknowledges a queued job, not completed updates. Location retains the path
// to the status checker. Body owns the response bytes without interpreting a
// synchronous response or an asynchronous acknowledgment as a completion flag.
type AreaUpdateResult struct {
	StatusCode int
	Location   string
	Body       []byte
}

// UpdateByAreas updates contacts selected by circles, polygons or rectangles
// at PUT /api/v5.0/address-book/addresses/update-by-areas. At least one selected
// area and one update field are required. Query and BoundingBox are optional.
// Fields are sent under data, preserving explicit zero, false, empty and null
// values. Supply writable fields such as address_alias, address_custom_data,
// member_id, service_time or eligible_depot; the API determines valid values.
// The method preserves HTTP 200/202 responses without polling or fetching the
// returned Location. It does not modify the supplied filter, fields or client.
func (s *V5Service) UpdateByAreas(filter *AreaFilter, fields V5ContactFields) (*AreaUpdateResult, error) {
	if filter == nil || len(filter.SelectedAreas) == 0 {
		return nil, errors.New("addressbook: at least one selected area is required")
	}
	if len(fields) == 0 {
		return nil, errors.New("addressbook: update fields are required")
	}
	request := &struct {
		Filter *AreaFilter     `json:"filter"`
		Data   V5ContactFields `json:"data"`
	}{Filter: filter, Data: fields}
	response, status, headers, err := s.Client.DoNoDecodeWithHeaders(http.MethodPut, v5AddressesEndpoint+"/update-by-areas", request)
	if err != nil && err != route4me.InvalidStatusCode {
		return nil, err
	}
	if status != http.StatusOK && status != http.StatusAccepted {
		return nil, &HTTPError{StatusCode: status, Body: response}
	}
	return &AreaUpdateResult{StatusCode: status, Location: headers.Get("Location"), Body: response}, nil
}
