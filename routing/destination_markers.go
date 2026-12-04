package routing

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
)

const visitAction = "/actions/address/update_address_visited.php"

// DestinationMarker identifies a stop for visit or departure updates.
// A nil MemberID omits the optional member filter.
type DestinationMarker struct {
	RouteID   string
	AddressID string
	MemberID  *int64
}

// SetAddressVisited uses the PUT visit action and returns the server's status flag.
func (s *Service) SetAddressVisited(marker DestinationMarker, visited bool) (bool, error) {
	body, err := s.sendDestinationMarker(http.MethodPut, visitAction, marker, "is_visited", visited)
	if err != nil {
		return false, err
	}
	return markerStatus(body)
}

// SetAddressVisitedLegacy uses the legacy GET action and returns the reported
// number of updated addresses. It sends an explicit zero when clearing a visit.
func (s *Service) SetAddressVisitedLegacy(marker DestinationMarker, visited bool) (int64, error) {
	body, err := s.sendDestinationMarker(http.MethodGet, visitAction, marker, "is_visited", visited)
	if err != nil {
		return 0, err
	}
	var count json.Number
	if err := json.Unmarshal(body, &count); err != nil {
		return 0, err
	}
	return count.Int64()
}

// SetAddressDepartedLegacy uses the legacy GET departure action and returns
// the server's status flag. It sends an explicit zero when clearing departure.
func (s *Service) SetAddressDepartedLegacy(marker DestinationMarker, departed bool) (bool, error) {
	body, err := s.sendDestinationMarker(http.MethodGet, markAddressDepartedEndpoint, marker, "is_departed", departed)
	if err != nil {
		return false, err
	}
	return markerStatus(body)
}

func (s *Service) sendDestinationMarker(method, path string, marker DestinationMarker, field string, enabled bool) ([]byte, error) {
	if marker.RouteID == "" || marker.AddressID == "" {
		return nil, errors.New("routing: route and address IDs are required")
	}
	value := "0"
	if enabled {
		value = "1"
	}
	query := url.Values{"api_key": {s.Client.APIKey}, "route_id": {marker.RouteID}, "address_id": {marker.AddressID}, field: {value}}
	if marker.MemberID != nil {
		query.Set("member_id", strconv.FormatInt(*marker.MemberID, 10))
	}
	req, err := http.NewRequest(method, s.Client.BaseURL+path, nil)
	if err != nil {
		return nil, err
	}
	req.URL.RawQuery = query.Encode()
	return sendStopStatusRequest(s.Client.Client, req)
}

func markerStatus(body []byte) (bool, error) {
	var result struct {
		Status *bool `json:"status"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return false, err
	}
	if result.Status == nil {
		return false, errors.New("routing: expected a destination status flag")
	}
	return *result.Status, nil
}
