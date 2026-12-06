package telematics

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/route4me/route4me-go-sdk"
)

// GatewayBaseURL is the public production telematics gateway host.
const GatewayBaseURL = "https://production-api-telematics.route4me.com"

// GatewayService accesses telematics gateway connections with an existing API token.
// RegisterVirtualVendorAccount explicitly registers a member with an account API key.
// Constructing the service sends no request.
type GatewayService struct {
	Client   *http.Client
	baseURL  string
	apiToken string
}

// NewGatewayService creates a service using the public telematics gateway.
func NewGatewayService(apiToken string) *GatewayService {
	return NewGatewayServiceWithOptions(apiToken, route4me.DefaultTimeout, GatewayBaseURL)
}

// NewGatewayServiceWithOptions selects a custom timeout and base URL.
func NewGatewayServiceWithOptions(apiToken string, timeout time.Duration, baseURL string) *GatewayService {
	return &GatewayService{Client: &http.Client{Timeout: timeout}, baseURL: baseURL, apiToken: apiToken}
}

// GatewayConnection describes a gateway connection. Response credential fields
// should not be logged. IDs retain exact numeric text; raw reload timestamps and
// metadata preserve the API representation without converting numbers to float64.
type GatewayConnection struct {
	ID                         json.Number     `json:"id"`
	UserID                     json.Number     `json:"user_id"`
	Name                       string          `json:"name"`
	Vendor                     string          `json:"vendor"`
	VendorID                   json.Number     `json:"vendor_id"`
	Host                       *string         `json:"host"`
	ProviderAPIKey             *string         `json:"api_key"`
	AccountID                  *string         `json:"account_id"`
	Username                   *string         `json:"username"`
	Password                   *string         `json:"password"`
	Token                      string          `json:"connection_token"`
	IsEnabled                  *route4me.Bool  `json:"is_enabled"`
	VehiclePositionRefreshRate *int64          `json:"vehicle_position_refresh_rate"`
	MaxIdleTime                *int64          `json:"max_idle_time"`
	SyncedVehiclesCount        *int64          `json:"synced_vehicles_count"`
	TotalVehiclesCount         *int64          `json:"total_vehicles_count"`
	TotalAddressesCount        *int64          `json:"total_addresses_count"`
	LastVehiclesReload         json.RawMessage `json:"last_vehicles_reload"`
	LastAddressesReload        json.RawMessage `json:"last_addresses_reload"`
	LastPositionReload         json.RawMessage `json:"last_position_reload"`
	CreatedAt                  *string         `json:"created_at"`
	UpdatedAt                  *string         `json:"updated_at"`
	Metadata                   json.RawMessage `json:"metadata"`
}

// List reads GET /api/connections using only the api_token query credential.
// It preserves the returned array order; an empty array remains non-nil and a
// null response returns nil. It makes no authentication or registration request.
func (s *GatewayService) List() ([]GatewayConnection, error) {
	if s.apiToken == "" {
		return nil, errors.New("telematics: API token is required")
	}
	request, err := http.NewRequest(http.MethodGet, s.baseURL+"/api/connections", nil)
	if err != nil {
		return nil, err
	}
	params := request.URL.Query()
	params.Set("api_token", s.apiToken)
	request.URL.RawQuery = params.Encode()
	request.Header.Set("Accept", "application/json")
	var result []GatewayConnection
	if err := doConnectionRequest(s.Client, request, &result); err != nil {
		return nil, err
	}
	return result, nil
}
