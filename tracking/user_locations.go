package tracking

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
)

const userLocationsEndpoint = "/api/track/view_user_locations.php"

// UserLocation contains the member and positions returned by a user location lookup.
type UserLocation struct {
	Member    LocationMember `json:"member_data"`
	Tracking  UserPositions  `json:"tracking"`
	FromCache bool           `json:"from_cache"`
}

// LocationMember identifies a member in user location results.
type LocationMember struct {
	ID        json.Number `json:"member_id"`
	FirstName string      `json:"member_first_name"`
	LastName  string      `json:"member_last_name"`
	Email     string      `json:"member_email"`
}

// UserPosition is a reported device location associated with a member.
type UserPosition struct {
	RouteID           string      `json:"route_id"`
	DeviceID          string      `json:"device_id"`
	Latitude          float64     `json:"position_lat"`
	Longitude         float64     `json:"position_lng"`
	ActivityTimestamp json.Number `json:"activity_timestamp"`
}

// UserPositions normalizes the API's single-position and list representations.
type UserPositions []UserPosition

// UnmarshalJSON accepts a single position, a list of positions, or null.
func (p *UserPositions) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if len(data) > 0 && data[0] == '{' {
		var one UserPosition
		if err := json.Unmarshal(data, &one); err != nil {
			return err
		}
		*p = UserPositions{one}
		return nil
	}
	return json.Unmarshal(data, (*[]UserPosition)(p))
}

type userLocations []UserLocation

func (locations *userLocations) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if len(data) == 0 || data[0] != '{' {
		return json.Unmarshal(data, (*[]UserLocation)(locations))
	}
	// Some responses key the records by member. Use stable ordering for callers.
	var records map[string]UserLocation
	if err := json.Unmarshal(data, &records); err != nil {
		return err
	}
	result := make([]UserLocation, 0, len(records))
	if len(records) <= 1 {
		for _, record := range records {
			result = append(result, record)
		}
	} else {
		keys := make([]string, 0, len(records))
		for key := range records {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			result = append(result, records[key])
		}
	}
	*locations = result
	return nil
}

// GetUserLocations retrieves the locations visible to this account.
func (s *Service) GetUserLocations() ([]UserLocation, error) {
	return s.userLocations(nil)
}

// GetUserLocationsForRoute retrieves account locations once and selects the
// positions whose route_id exactly matches routeID. The filtering happens in
// the SDK. Returned members and their matching positions keep their order.
// A successful lookup with no matches returns an empty slice.
func (s *Service) GetUserLocationsForRoute(routeID string) ([]UserLocation, error) {
	if routeID == "" {
		return nil, errors.New("tracking: a route ID is required")
	}
	locations, err := s.GetUserLocations()
	if err != nil {
		return nil, err
	}
	return locationsForRoute(locations, routeID), nil
}

// locations is owned by this lookup. Filter positions once and count the
// surviving members before deciding whether a separate member slice is needed.
func locationsForRoute(locations []UserLocation, routeID string) []UserLocation {
	count := 0
	for i := range locations {
		locations[i].Tracking = positionsForRoute(locations[i].Tracking, routeID)
		if len(locations[i].Tracking) != 0 {
			count++
		}
	}
	if count == 0 {
		return []UserLocation{}
	}
	if count == len(locations) {
		return locations
	}
	// A partial result must release excluded member records and their metadata.
	matches := make([]UserLocation, 0, count)
	for i := range locations {
		if len(locations[i].Tracking) != 0 {
			matches = append(matches, locations[i])
		}
	}
	return matches
}

// positions belongs to this lookup. Keep its slice if every position matches.
// For partial matches, copy the selected positions so a small result can let
// go of a large response and its excluded device and route strings.
func positionsForRoute(positions UserPositions, routeID string) UserPositions {
	for i := range positions {
		if positions[i].RouteID == routeID {
			continue
		}
		matches := append(UserPositions(nil), positions[:i]...)
		for j := i + 1; j < len(positions); j++ {
			if positions[j].RouteID == routeID {
				matches = append(matches, positions[j])
			}
		}
		return matches
	}
	return positions
}

// SearchUserLocations searches by member ID, name, or email.
func (s *Service) SearchUserLocations(query string) ([]UserLocation, error) {
	return s.userLocations(&struct {
		Query string `http:"query"`
	}{query})
}

func (s *Service) userLocations(params interface{}) ([]UserLocation, error) {
	var locations userLocations
	if err := s.Client.Do(http.MethodGet, userLocationsEndpoint, params, &locations); err != nil {
		return nil, err
	}
	return locations, nil
}
