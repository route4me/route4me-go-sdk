package territories

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"

	"github.com/route4me/route4me-go-sdk"
)

const automaticTerritoriesPath = "/api/v5.0/automatic-territories"

// AutomaticTerritoryAddress is an input point for automatic territory generation.
// ID may be a string or a number; json.Number preserves large numeric IDs.
type AutomaticTerritoryAddress struct {
	ID        interface{} `json:"id"`
	Latitude  float64     `json:"lat"`
	Longitude float64     `json:"lng"`
}

// AutomaticTerritoriesRequest contains the points and clustering parameters.
// Mode defaults to zero. Nil Params and Addresses are sent as empty arrays.
// Params accepts numeric or string values as required by the selected API mode.
type AutomaticTerritoriesRequest struct {
	Addresses []AutomaticTerritoryAddress `json:"addresses"`
	Mode      int                         `json:"mode"`
	Params    []interface{}               `json:"params"`
}

// AutomaticTerritoriesJob is the acknowledgement of a submitted job.
// JobID comes from X-job-id, falling back to job_id in a JSON response body.
// Location and Body preserve the response without following or polling the job.
type AutomaticTerritoriesJob struct {
	JobID      string
	Location   string
	StatusCode int
	Body       []byte
}

// AutomaticTerritoriesJobStatus preserves a status response. A 303 response
// exposes its Location without following it or inferring completion. For a 200
// JSON response, Status contains the API's status value, such as "processing".
type AutomaticTerritoriesJobStatus struct {
	Status     string
	Location   string
	StatusCode int
	Body       []byte
}

// AutomaticTerritoriesHTTPError preserves an unsuccessful response, including
// a 409 response when a requested job result is not yet available.
type AutomaticTerritoriesHTTPError struct {
	StatusCode int
	Body       []byte
}

func (e *AutomaticTerritoriesHTTPError) Error() string {
	return fmt.Sprintf("automatic territories: HTTP %d", e.StatusCode)
}

func automaticTerritoriesResponse(client *route4me.Client, method, path string, data interface{}, allowed ...int) ([]byte, int, http.Header, error) {
	body, status, headers, err := client.DoNoDecodeWithHeaders(method, path, data)
	if err != nil && err != route4me.InvalidStatusCode {
		return body, status, headers, err
	}
	for _, code := range allowed {
		if status == code {
			return body, status, headers, nil
		}
	}
	return body, status, headers, &AutomaticTerritoriesHTTPError{StatusCode: status, Body: body}
}

// CreateAutomaticTerritoriesJob submits points for asynchronous clustering.
// It accepts the 202/header acknowledgement and the 200/JSON acknowledgement
// used by the reference SDKs. It does not poll the job or create saved territories.
func (s *V5Service) CreateAutomaticTerritoriesJob(request *AutomaticTerritoriesRequest) (*AutomaticTerritoriesJob, error) {
	if request == nil {
		return nil, errors.New("automatic territories: request is required")
	}
	data := *request
	if data.Addresses == nil {
		data.Addresses = []AutomaticTerritoryAddress{}
	}
	if data.Params == nil {
		data.Params = []interface{}{}
	}
	body, status, headers, err := automaticTerritoriesResponse(s.Client, http.MethodPost, automaticTerritoriesPath, &data, http.StatusOK, http.StatusAccepted)
	if err != nil {
		return nil, err
	}
	result := &AutomaticTerritoriesJob{
		JobID: headers.Get("X-job-id"), Location: headers.Get("Location"), StatusCode: status, Body: body,
	}
	if result.JobID == "" && (status == http.StatusOK || len(body) != 0) {
		var acknowledgement struct {
			JobID string `json:"job_id"`
		}
		if err := json.Unmarshal(body, &acknowledgement); err == nil {
			result.JobID = acknowledgement.JobID
		} else if status == http.StatusOK {
			return nil, err
		}
	}
	return result, nil
}

// GetAutomaticTerritoriesJobStatus reads one status response without following
// redirects. It preserves the caller's HTTP client, transport, timeout and jar.
// A returned Location is information for the caller; this method never fetches it.
func (s *V5Service) GetAutomaticTerritoriesJobStatus(jobID string) (*AutomaticTerritoriesJobStatus, error) {
	if jobID == "" {
		return nil, errors.New("automatic territories: job ID is required")
	}
	client := *s.Client
	httpClient := *client.Client
	httpClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	client.Client = &httpClient
	body, status, headers, err := automaticTerritoriesResponse(&client, http.MethodGet, automaticTerritoriesPath+"/job-tracker/status/"+url.PathEscape(jobID), nil, http.StatusOK, http.StatusSeeOther)
	if err != nil {
		return nil, err
	}
	result := &AutomaticTerritoriesJobStatus{Location: headers.Get("Location"), StatusCode: status, Body: body}
	if status == http.StatusOK {
		var response struct {
			Status string `json:"status"`
		}
		if err := json.Unmarshal(body, &response); err != nil {
			return nil, err
		}
		result.Status = response.Status
	}
	return result, nil
}

// GetAutomaticTerritoriesJobResult reads a job result as JSON. The complete
// payload is preserved because cluster geometry and mode-specific result fields
// have no fixed published schema. A not-yet-ready response remains an error.
func (s *V5Service) GetAutomaticTerritoriesJobResult(jobID string) (json.RawMessage, error) {
	if jobID == "" {
		return nil, errors.New("automatic territories: job ID is required")
	}
	body, _, _, err := automaticTerritoriesResponse(s.Client, http.MethodGet, automaticTerritoriesPath+"/job-tracker/result/"+url.PathEscape(jobID), nil, http.StatusOK)
	if err != nil {
		return nil, err
	}
	// ReadAll already gives this call ownership of the response bytes. Compact
	// valid JSON can be returned without RawMessage making another full copy.
	// Keep padded or invalid input on the original trimming and error path.
	if len(body) > 0 && body[0] > ' ' && body[len(body)-1] > ' ' && json.Valid(body) {
		return json.RawMessage(body[:len(body):len(body)]), nil
	}
	var result json.RawMessage
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, err
	}
	return result, nil
}
