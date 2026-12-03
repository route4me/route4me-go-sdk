package users

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/route4me/route4me-go-sdk"
)

// V5BaseURL is the base URL for API v5 member settings and account profiles.
const V5BaseURL = "https://wh.route4me.com/modules"

// V5Service reads member settings and account profiles from the API v5 host.
type V5Service struct {
	Client *route4me.Client
}

// NewV5Service creates a member service with the API v5 host and default timeout.
func NewV5Service(apiKey string) *V5Service {
	return NewV5ServiceWithOptions(apiKey, route4me.DefaultTimeout, V5BaseURL)
}

// NewV5ServiceWithOptions creates a member service with a custom timeout and base URL.
func NewV5ServiceWithOptions(apiKey string, timeout time.Duration, baseURL string) *V5Service {
	return &V5Service{Client: route4me.NewClientWithOptions(apiKey, timeout, baseURL)}
}

// MemberConfigurationQuery selects the settings to retrieve. Nil fields are omitted.
type MemberConfigurationQuery struct {
	MCS       *string `http:"mcs"`
	ConfigKey *string `http:"config_key"`
}

// MemberConfigurationSetting is a configuration entry for one member.
type MemberConfigurationSetting struct {
	MemberID       json.Number `json:"member_id"`
	ConfigKey      string      `json:"config_key"`
	ConfigValue    string      `json:"config_value"`
	IsHiddenValue  *bool       `json:"is_hidden_value,omitempty"`
	CanUnhideValue *bool       `json:"can_unhide_value,omitempty"`
}

// MemberConfigurationSettings holds the result and the member's configuration entries.
type MemberConfigurationSettings struct {
	Result string                       `json:"result,omitempty"`
	Status string                       `json:"status,omitempty"`
	Data   []MemberConfigurationSetting `json:"data"`
}

// GetMemberConfigurationSettings retrieves member settings. A nil query requests the full list.
func (s *V5Service) GetMemberConfigurationSettings(query *MemberConfigurationQuery) (*MemberConfigurationSettings, error) {
	if query == nil {
		query = &MemberConfigurationQuery{}
	}
	var settings MemberConfigurationSettings
	if err := s.Client.Do(http.MethodGet, "/api/v5.0/member-configuration-settings", query, &settings); err != nil {
		return nil, err
	}
	return &settings, nil
}
