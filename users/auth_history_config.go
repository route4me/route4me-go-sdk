package users

import (
	"errors"
	"net/http"
)

// AuthHistoryCapabilities describes the fields and search options available for authentication history.
type AuthHistoryCapabilities struct {
	SortableFields   []string `json:"sortable_fields"`
	FilterableFields []string `json:"filterable_fields"`
	Search           *bool    `json:"search"`
}

// AuthHistoryPreferences describes the authentication history service's search and pagination settings.
type AuthHistoryPreferences struct {
	ForceServerSideSearch *bool `json:"force_server_side_search"`
	PartialLoad           *bool `json:"partial_load"`
	SimplePagination      *bool `json:"simple_pagination"`
}

// AuthHistoryConfig is the configuration returned by the v5 authentication history API.
type AuthHistoryConfig struct {
	Capabilities *AuthHistoryCapabilities `json:"api_capabilities"`
	Preferences  *AuthHistoryPreferences  `json:"api_preferences"`
}

// GetAuthHistoryConfig reads authentication history capabilities and preferences.
func (s *V5Service) GetAuthHistoryConfig() (*AuthHistoryConfig, error) {
	var config *AuthHistoryConfig
	if err := s.Client.Do(http.MethodGet, "/api/v5.0/auth-history/apiconf", nil, &config); err != nil {
		return nil, err
	}
	if config == nil {
		return nil, errors.New("users: expected an authentication history configuration object")
	}
	return config, nil
}
