package territories

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/route4me/route4me-go-sdk"
)

// V5BaseURL is the base URL for the v5 territory and avoidance-zone endpoints.
const V5BaseURL = "https://wh.route4me.com/modules"

// V5Service manages automatic territory jobs and reads v5 territories and zones.
type V5Service struct {
	Client *route4me.Client
}

// NewV5Service uses the published API v5 host and default timeout.
func NewV5Service(apiKey string) *V5Service {
	return NewV5ServiceWithOptions(apiKey, route4me.DefaultTimeout, V5BaseURL)
}

// NewV5ServiceWithOptions uses the supplied timeout and base URL.
func NewV5ServiceWithOptions(apiKey string, timeout time.Duration, baseURL string) *V5Service {
	return &V5Service{Client: route4me.NewClientWithOptions(apiKey, timeout, baseURL)}
}

// AvoidanceZoneQuery optionally limits v5 avoidance zones by center and radius.
// Nil fields leave the corresponding API defaults in effect.
type AvoidanceZoneQuery struct {
	Latitude  *float64
	Longitude *float64
	Distance  *float64
}

// TerritoryQuery selects v5 territories and the associated address and order
// details. Non-nil pointer fields send their values even when zero or false.
type TerritoryQuery struct {
	Latitude       *float64
	Longitude      *float64
	Date           string
	ScheduledStart string
	ScheduledEnd   string
	Addresses      *bool
	Orders         *bool
	AddressesCount *bool
	OrdersCount    *bool
}

// V5Territory contains a territory and any related IDs and counts requested.
type V5Territory struct {
	ID             string         `json:"territory_id"`
	Name           string         `json:"territory_name"`
	Color          string         `json:"territory_color"`
	MemberID       json.Number    `json:"member_id"`
	Territory      TerritoryShape `json:"territory"`
	Addresses      []json.Number  `json:"addresses"`
	Orders         []json.Number  `json:"orders"`
	AddressesCount *json.Number   `json:"addresses_count"`
	OrdersCount    *json.Number   `json:"orders_count"`
}

func setNumber(params url.Values, name string, value *float64) {
	if value != nil {
		params.Set(name, strconv.FormatFloat(*value, 'f', -1, 64))
	}
}

func setFlag(params url.Values, name string, value *bool) {
	if value != nil {
		params.Set(name, strconv.FormatBool(*value))
	}
}

func (s *V5Service) get(path string, params url.Values, out interface{}) error {
	if len(params) != 0 {
		path += "?" + params.Encode()
	}
	return s.Client.Do(http.MethodGet, path, nil, out)
}

// GetAvoidanceZones lists v5 avoidance zones. A nil query applies no filter.
func (s *V5Service) GetAvoidanceZones(query *AvoidanceZoneQuery) ([]AvoidanceZone, error) {
	params := url.Values{}
	if query != nil {
		setNumber(params, "position_lat", query.Latitude)
		setNumber(params, "position_lng", query.Longitude)
		setNumber(params, "distance", query.Distance)
	}
	var response struct {
		Results []AvoidanceZone `json:"results"`
	}
	if err := s.get("/api/v5.0/avoidance", params, &response); err != nil {
		return nil, err
	}
	return response.Results, nil
}

// GetTerritories lists v5 territories with any requested address or order details.
func (s *V5Service) GetTerritories(query *TerritoryQuery) ([]V5Territory, error) {
	params := url.Values{}
	if query != nil {
		setNumber(params, "lat", query.Latitude)
		setNumber(params, "lng", query.Longitude)
		setFlag(params, "addresses", query.Addresses)
		setFlag(params, "orders", query.Orders)
		setFlag(params, "addresses_count", query.AddressesCount)
		setFlag(params, "orders_count", query.OrdersCount)
		if query.Date != "" {
			params.Set("date", query.Date)
		}
		if query.ScheduledStart != "" {
			params.Set("scheduled_start", query.ScheduledStart)
		}
		if query.ScheduledEnd != "" {
			params.Set("scheduled_end", query.ScheduledEnd)
		}
	}
	var response struct {
		Results []V5Territory `json:"results"`
	}
	if err := s.get("/api/v5.0/territories", params, &response); err != nil {
		return nil, err
	}
	return response.Results, nil
}
