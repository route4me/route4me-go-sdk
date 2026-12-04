package vehicles

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"

	"github.com/route4me/route4me-go-sdk"
)

// VehicleJobResponse preserves a vehicle job's HTTP status and complete JSON
// body. Published clients use different payload models, so the body is not
// coerced into a status string or interpreted as job completion. Body belongs
// to the caller and retains whitespace, numeric precision and unknown fields.
type VehicleJobResponse struct {
	StatusCode int
	Body       json.RawMessage
}

// GetJobStatus reads one vehicle job status response. It accepts HTTP 200 and
// 202 and uses the caller's configured client. It does not poll the job.
func (s *V5Service) GetJobStatus(jobID string) (*VehicleJobResponse, error) {
	return s.vehicleJobResponse("status", jobID)
}

// GetJobResult reads one vehicle job result response. It accepts HTTP 200 and
// 202 without inferring completion from either status. It does not poll the job
// or follow URLs contained in the response body.
func (s *V5Service) GetJobResult(jobID string) (*VehicleJobResponse, error) {
	return s.vehicleJobResponse("result", jobID)
}

func (s *V5Service) vehicleJobResponse(kind, jobID string) (*VehicleJobResponse, error) {
	if jobID == "" || jobID == "." || jobID == ".." {
		return nil, errors.New("vehicles: a job ID is required")
	}
	endpoint := v5VehiclesEndpoint + "/job-tracker/" + kind + "/" + url.PathEscape(jobID)
	body, status, err := s.Client.DoNoDecodeWithStatus(http.MethodGet, endpoint, nil)
	if err != nil && err != route4me.InvalidStatusCode {
		return nil, err
	}
	if status != http.StatusOK && status != http.StatusAccepted {
		return nil, &HTTPError{StatusCode: status, Body: body}
	}
	if !json.Valid(body) {
		var invalid json.RawMessage
		return nil, json.Unmarshal(body, &invalid)
	}
	return &VehicleJobResponse{StatusCode: status, Body: json.RawMessage(body[:len(body):len(body)])}, nil
}
