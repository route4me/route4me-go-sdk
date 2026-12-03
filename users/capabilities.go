package users

import "net/http"

// MemberCapabilities contains the capabilities associated with the client's API key.
type MemberCapabilities struct {
	Avoid           []string          `json:"avoid"`
	AvoidRoads      []string          `json:"avoid_roads"`
	Features        map[string]bool   `json:"features"`
	TravelModes     map[string]string `json:"travelModes"`
	NavigateBy      []string          `json:"navigateBy"`
	LicensedModules []string          `json:"LicensedModules"`
	Commercial      *bool             `json:"commercial,omitempty"`
}

// GetMemberCapabilities retrieves supported route options, feature flags and licensed modules.
func (s *Service) GetMemberCapabilities() (*MemberCapabilities, error) {
	var result MemberCapabilities
	if err := s.Client.Do(http.MethodGet, "/api/member/capabilities.php", nil, &result); err != nil {
		return nil, err
	}
	return &result, nil
}
