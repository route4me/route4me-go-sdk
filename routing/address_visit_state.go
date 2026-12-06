package routing

import "net/http"

// SetDestinationDetectedFlags updates both detected visit and departure flags
// in one PUT to /api.v4/address.php. Both JSON booleans are always sent, including
// false. This is the combined form of the PHP markAddress operation; the existing
// single-flag methods continue to omit the flag they do not update.
func (s *Service) SetDestinationDetectedFlags(routeID string, destinationID int64, visited, departed bool) (*Address, error) {
	result, err := s.updateDestinationDetection(routeID, destinationID, destinationDetection{Visited: &visited, Departed: &departed})
	if err != nil {
		return nil, &stopStatusRequestError{cause: err}
	}
	return result, nil
}

// SetAddressVisitedForMember sends the published bodyless PUT to
// /api/address/update_address_visited.php. It sends route_id, address_id,
// member_id and is_visited (1 or 0) in the query, together with the API key.
// The member ID is always included, even when zero. Route/address IDs are opaque.
// This is distinct from SetAddressVisited's /actions/address/ endpoint; it does
// not attempt that path or an unverified POST variant as a fallback.
//
// The configured host is preserved. The published host is https://api.route4me.com;
// callers can select it with route4me.NewClientWithOptions when constructing the
// Service. HTTP 200 returns unmodified response bytes because the cited request
// has no verified response schema. Other statuses return RouteStatusHTTPError.
// The SDK does not infer success from body contents, follow redirects or retry.
func (s *Service) SetAddressVisitedForMember(routeID, addressID string, memberID int64, visited bool) ([]byte, error) {
	marker := DestinationMarker{RouteID: routeID, AddressID: addressID, MemberID: &memberID}
	body, err := s.sendDestinationMarker(http.MethodPut, "/api/address/update_address_visited.php", marker, "is_visited", visited)
	if err != nil {
		return nil, &stopStatusRequestError{cause: err}
	}
	return body, nil
}
