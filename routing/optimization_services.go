package routing

import (
	"errors"
	"net/http"

	"github.com/route4me/route4me-go-sdk/utils"
)

const (
	hybridOptimizationEndpoint = "/api.v4/hybrid_date_optimization.php"
	optimizationTimeEndpoint   = "/api.v4/predict-optimization-time.php"
)

// HybridOptimizationParameters selects a scheduled date and local timezone.
type HybridOptimizationParameters struct {
	// TargetDateString is the scheduled date in YYYY-MM-DD format.
	TargetDateString string `http:"target_date_string"`
	// TimezoneOffsetMinutes is the local UTC offset. A non-nil zero selects UTC.
	TimezoneOffsetMinutes *int `http:"timezone_offset_minutes"`
}

// OptimizationTimePrediction contains duration estimates for optimization stages.
type OptimizationTimePrediction struct {
	TimePrediction []TimePredictionModel `json:"time-prediction"`
}

// TimePredictionModel describes a stage such as matrix, optimization, or direction.
type TimePredictionModel struct {
	Model string `json:"model"`
	// Value is nil when the API does not provide an estimate.
	Value *int64 `json:"value"`
	Unit  string `json:"unit"`
}

// GetHybridOptimization retrieves the hybrid optimization for a scheduled date.
func (s *Service) GetHybridOptimization(parameters *HybridOptimizationParameters) (*DataObject, error) {
	if parameters == nil {
		return nil, errors.New("hybrid optimization parameters are required")
	}
	response := &DataObject{}
	err := s.Client.Do(http.MethodGet, hybridOptimizationEndpoint, parameters, response)
	return response, err
}

// PredictOptimizationTime estimates processing time for the supplied optimization.
// Estimates are returned with their stage names and units.
func (s *Service) PredictOptimizationTime(parameters *OptimizationParameters) (*OptimizationTimePrediction, error) {
	if parameters == nil {
		return nil, errors.New("optimization parameters are required")
	}
	response := &OptimizationTimePrediction{}
	err := s.Client.Do(http.MethodPost, optimizationTimeEndpoint, parameters, response)
	return response, err
}

type updateOptimizationDestinationRequest struct {
	*Address
	ProblemQueryID     string `http:"optimization_problem_id" json:"-"`
	DestinationQueryID string `http:"route_destination_id" json:"-"`
	RouteQueryID       string `http:"route_id" json:"-"`
}

// UpdateOptimizationDestination updates a destination using its optimization and
// destination IDs. It returns the matching address from the optimization response
// without changing the supplied address.
func (s *Service) UpdateOptimizationDestination(address *Address) (*Address, error) {
	if address == nil || address.OptimizationProblemID == "" || address.RouteDestinationID == "" {
		return nil, errors.New("optimization problem and destination IDs are required")
	}
	request := &updateOptimizationDestinationRequest{
		Address:            address,
		ProblemQueryID:     address.OptimizationProblemID,
		DestinationQueryID: address.RouteDestinationID.String(),
		RouteQueryID:       address.RouteID,
	}
	response := &DataObject{}
	if err := s.Client.Do(http.MethodPut, optimizationEndpoint, request, response); err != nil {
		return nil, err
	}
	for i := range response.Addresses {
		if response.Addresses[i].RouteDestinationID == address.RouteDestinationID {
			return &response.Addresses[i], nil
		}
	}
	return nil, utils.ErrOperationFailed
}
