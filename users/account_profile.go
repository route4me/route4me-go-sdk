package users

import (
	"encoding/json"
	"net/http"
)

// AccountProfile describes the member associated with the current API key.
// The profile can contain the API key itself.
type AccountProfile struct {
	Email          string      `json:"email"`
	MemberID       json.Number `json:"member_id"`
	RootMemberID   json.Number `json:"root_member_id"`
	APIKey         string      `json:"api_key,omitempty"`
	PreferredUnits string      `json:"preferred_units"`
}

// GetAccountProfile retrieves the profile and unit preference for the current member.
func (service *V5Service) GetAccountProfile() (*AccountProfile, error) {
	var profile AccountProfile
	if err := service.Client.Do(http.MethodGet, "/api/v5.0/profile-api", nil, &profile); err != nil {
		return nil, err
	}
	return &profile, nil
}
