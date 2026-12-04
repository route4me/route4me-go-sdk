package addressbook

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"

	"github.com/route4me/route4me-go-sdk"
)

// ContactJobStatus holds one status response. A 303 supplies a result Location.
// RunningTime is the X-R4M-Async-Job-Running-Time header, in seconds when set.
// Body preserves the original bytes, including an empty redirect response.
type ContactJobStatus struct {
	StatusCode  int
	Location    string
	RunningTime string
	Body        []byte
}

func contactJobPath(operation, jobID string) (string, error) {
	if jobID == "" || jobID == "." || jobID == ".." {
		return "", errors.New("addressbook: a job ID is required")
	}
	return v5AddressesEndpoint + "/job-tracker/" + operation + "/" + url.PathEscape(jobID), nil
}

// GetJobStatus retrieves the status of an asynchronous v5 address book job.
// The configured transport, timeout and cookie jar are used for one request.
// The caller can inspect a 303 Location and decide when to request the result.
func (s *V5Service) GetJobStatus(jobID string) (*ContactJobStatus, error) {
	path, err := contactJobPath("status", jobID)
	if err != nil {
		return nil, err
	}
	client := *s.Client
	httpClient := *client.Client
	httpClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	client.Client = &httpClient
	body, status, headers, err := client.DoNoDecodeWithHeaders(http.MethodGet, path, nil)
	if err != nil && err != route4me.InvalidStatusCode {
		return nil, err
	}
	if status != http.StatusOK && status != http.StatusSeeOther {
		return nil, &HTTPError{StatusCode: status, Body: body}
	}
	return &ContactJobStatus{
		StatusCode: status, Location: headers.Get("Location"),
		RunningTime: headers.Get("X-R4M-Async-Job-Running-Time"), Body: body,
	}, nil
}

// GetJobResult reads the JSON result of an asynchronous v5 address book job.
// It preserves unknown fields, numeric precision and the job's result shape.
func (s *V5Service) GetJobResult(jobID string) (json.RawMessage, error) {
	path, err := contactJobPath("result", jobID)
	if err != nil {
		return nil, err
	}
	body, err := s.contactRequest(http.MethodGet, path, nil)
	if err != nil {
		return nil, err
	}
	if !json.Valid(body) {
		var invalid json.RawMessage
		return nil, json.Unmarshal(body, &invalid)
	}
	return json.RawMessage(body[:len(body):len(body)]), nil
}
