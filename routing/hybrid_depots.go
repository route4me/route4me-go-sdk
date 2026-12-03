package routing

import (
	"errors"
	"net/http"

	"github.com/route4me/route4me-go-sdk/utils"
)

// HybridDepot is a depot address and its coordinates. Zero coordinates are
// sent explicitly so depots on the equator or prime meridian are represented.
type HybridDepot struct {
	Address   string  `json:"address"`
	Latitude  float64 `json:"lat"`
	Longitude float64 `json:"lng"`
}

// HybridDepotParameters selects the optimization, the new depots, and whether
// they replace the old depots. The default keeps the existing depots.
type HybridDepotParameters struct {
	ProblemID       string        `json:"optimization_problem_id"`
	DeleteOldDepots bool          `json:"delete_old_depots"`
	NewDepots       []HybridDepot `json:"new_depots"`
}

// AddDepotsToHybridOptimization sends depot changes and returns the API status.
// The documented API host for this operation is https://api.route4me.com.
func (s *Service) AddDepotsToHybridOptimization(params *HybridDepotParameters) (bool, error) {
	if params == nil || params.ProblemID == "" || params.NewDepots == nil {
		return false, errors.New("routing: optimization problem ID and new depot list are required")
	}
	var result utils.StatusResponse
	if err := s.Client.Do(http.MethodPost, "/api/change_hybrid_optimization_depot.php", params, &result); err != nil {
		return false, err
	}
	return result.Status, nil
}
