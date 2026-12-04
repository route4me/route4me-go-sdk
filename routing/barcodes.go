package routing

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
)

const barcodeEndpoint = "/api/v5.0/address-barcodes"

// BarcodeQuery selects a page of scanned codes. Nil fields are omitted.
// Use the cursor returned by the previous page to request another page.
type BarcodeQuery struct {
	RouteID            *string
	RouteDestinationID *int64
	Limit              *uint64
	Cursor             *string
}

// BarcodePage retains each scan as JSON, including exact IDs and coordinates.
type BarcodePage struct {
	Status         json.RawMessage   `json:"status"`
	NextPageCursor *string           `json:"next_page_cursor"`
	Data           []json.RawMessage `json:"data"`
}

// GetAddressBarcodes retrieves one page in server order.
func (s *V5Service) GetAddressBarcodes(query *BarcodeQuery) (*BarcodePage, error) {
	fields := url.Values{}
	if query != nil {
		if query.RouteID != nil {
			fields.Set("route_id", *query.RouteID)
		}
		if query.RouteDestinationID != nil {
			fields.Set("route_destination_id", strconv.FormatInt(*query.RouteDestinationID, 10))
		}
		if query.Limit != nil {
			fields.Set("limit", strconv.FormatUint(*query.Limit, 10))
		}
		if query.Cursor != nil {
			fields.Set("cursor", *query.Cursor)
		}
	}
	body, err := s.v5JSONRequest(http.MethodGet, barcodeEndpoint, fields, nil)
	if err != nil {
		return nil, err
	}
	var page *BarcodePage
	if err := json.Unmarshal(body, &page); err != nil {
		return nil, err
	}
	if page == nil {
		return nil, errors.New("routing: expected a barcode page")
	}
	return page, nil
}

// SaveAddressBarcodes submits the ordered scan objects and returns the API's
// JSON acknowledgment. The caller supplies the scan fields, including lng
// as used in the public cURL examples, and controls omitted and zero values.
func (s *V5Service) SaveAddressBarcodes(routeID string, destinationID int64, scans []json.RawMessage) (json.RawMessage, error) {
	if routeID == "" || scans == nil {
		return nil, errors.New("routing: a route ID and barcode array are required")
	}
	for _, scan := range scans {
		if !isJSONObject(scan) {
			return nil, errors.New("routing: a barcode scan must be a JSON object")
		}
	}
	payload, err := json.Marshal(struct {
		RouteID       string            `json:"route_id"`
		DestinationID int64             `json:"route_destination_id"`
		Barcodes      []json.RawMessage `json:"barcodes"`
	}{routeID, destinationID, scans})
	if err != nil {
		return nil, err
	}
	body, err := s.v5JSONRequest(http.MethodPost, barcodeEndpoint, nil, payload)
	if err != nil {
		return nil, err
	}
	if !isJSONObject(body) {
		return nil, errors.New("routing: expected a barcode acknowledgment object")
	}
	return body, nil
}
