package telematics

import (
	"encoding/json"

	"github.com/route4me/route4me-go-sdk"
)

// ConnectionParameters contains legacy v4 vendor connection settings.
// Nil fields are omitted. Non-nil pointers send their values even when empty,
// false, or zero. ProviderAPIKey is the vendor credential sent in the form;
// it is separate from the Route4Me API key used to construct the service.
type ConnectionParameters struct {
	Name                       *string `form:"name"`
	Vendor                     *string `form:"vendor"`
	VendorID                   *int64  `form:"vendor_id"`
	Host                       *string `form:"host"`
	ProviderAPIKey             *string `form:"api_key"`
	AccountID                  *string `form:"account_id"`
	Username                   *string `form:"username"`
	Password                   *string `form:"password"`
	IsEnabled                  *bool   `form:"is_enabled"`
	VehiclePositionRefreshRate *int    `form:"vehicle_position_refresh_rate"`
	UserID                     *int64  `form:"user_id"`
	ValidateRemoteCredentials  *bool   `form:"validate_remote_credentials"`
}

// Connection describes a legacy v4 telematics connection. Credential fields
// can be present in responses and should not be logged.
type Connection struct {
	ID                         json.Number            `json:"id"`
	Name                       string                 `json:"name"`
	Vendor                     string                 `json:"vendor"`
	VendorID                   json.Number            `json:"vendor_id"`
	Host                       string                 `json:"host"`
	ProviderAPIKey             string                 `json:"api_key"`
	AccountID                  string                 `json:"account_id"`
	Username                   string                 `json:"username"`
	Password                   string                 `json:"password"`
	Token                      string                 `json:"connection_token"`
	IsEnabled                  *route4me.Bool         `json:"is_enabled"`
	VehiclePositionRefreshRate *int                   `json:"vehicle_position_refresh_rate"`
	MaxIdleTime                *int                   `json:"max_idle_time"`
	UserID                     json.Number            `json:"user_id"`
	LastVehiclesReload         string                 `json:"last_vehicles_reload"`
	LastAddressesReload        string                 `json:"last_addresses_reload"`
	LastPositionReload         string                 `json:"last_position_reload"`
	CreatedAt                  string                 `json:"created_at"`
	UpdatedAt                  string                 `json:"updated_at"`
	Metadata                   map[string]interface{} `json:"metadata"`
	TotalVehiclesCount         *int                   `json:"total_vehicles_count"`
	TotalAddressesCount        *int                   `json:"total_addresses_count"`
	SyncedVehiclesCount        *int                   `json:"synced_vehicles_count"`
}

// MemberRegistration contains the API token for subsequent connection requests.
// ID accepts numeric and quoted numeric API representations.
type MemberRegistration struct {
	APIToken  string      `json:"api_token"`
	ID        json.Number `json:"id"`
	CreatedAt string      `json:"created_at"`
	UpdatedAt string      `json:"updated_at"`
}
