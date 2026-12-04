package addressbook

import (
	"errors"
	"net/http"

	"github.com/route4me/route4me-go-sdk/utils"
)

// SaveGeocodedAddresses saves previously geocoded addresses from temporary
// storage into the address book. Pass the storage ID as returned, including any
// leading zeros. The returned boolean is the server's status acknowledgment.
func (s *Service) SaveGeocodedAddresses(optimizationProblemID string) (bool, error) {
	if optimizationProblemID == "" {
		return false, errors.New("addressbook: a temporary optimization problem ID is required")
	}
	request := &struct {
		ID string `json:"optimization_problem_id"`
	}{ID: optimizationProblemID}
	var response utils.StatusResponse
	if err := s.Client.Do(http.MethodPost, "/api/address_book/save_geocoded.php", request, &response); err != nil {
		return false, err
	}
	return response.Status, nil
}
