package orders

import (
	"errors"
	"net/http"
)

// AssignOptimizationProfile assigns a profile to an existing order group and
// returns the response bytes. The aggregation API accepts both IDs as JSON
// strings. Successful responses can be JSON or plain text.
func (s *V5Service) AssignOptimizationProfile(optimizationProfileID, groupID string) ([]byte, error) {
	if optimizationProfileID == "" || groupID == "" {
		return nil, errors.New("orders: an optimization profile ID and group ID are required")
	}
	input := struct {
		GroupID   string `json:"group_id"`
		ProfileID string `json:"optimization_profile_id"`
	}{GroupID: groupID, ProfileID: optimizationProfileID}
	return s.sendPlatformJSON(http.MethodPost, "/api/v5.0/orders/aggregation/assign-optimization-profile", &input)
}
