package depots

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/route4me/route4me-go-sdk"
)

// JobBaseURL is the published depot-job API host, separate from the OA host.
const JobBaseURL = "https://apps.route4me.com"

// JobService accesses jobs and associated depots on the apps host.
// Get, List and GetDepotRoutes send the configured API key. View, Download,
// GetChannel and GetDocumentation use the published queryless requests.
// Configured HTTP transports, timeouts and cookies remain available to callers.
type JobService struct {
	Client *route4me.Client
}

// NewJobService creates a depot-job service with the published host and timeout.
// Construction sends no request. Only authenticated operations require a key.
func NewJobService(apiKey string) *JobService {
	return NewJobServiceWithOptions(apiKey, route4me.DefaultTimeout, JobBaseURL)
}

// NewJobServiceWithOptions selects a custom depot-job host and timeout.
func NewJobServiceWithOptions(apiKey string, timeout time.Duration, baseURL string) *JobService {
	return &JobService{Client: route4me.NewClientWithOptions(apiKey, timeout, baseURL)}
}

// Get reads /depots/api/v0.1/jobs/{id} with API-key query authentication.
// The recorded response is an array, even for a single ID. It is retained whole.
func (s *JobService) Get(id string) (*Response, error) {
	return s.readJobID("/depots/api/v0.1/jobs/", id, true)
}

// List reads /depots/api/v0.1/jobs/ with API-key query authentication.
// The response array and all job/count/status fields are retained without
// interpreting application status or requesting another page.
func (s *JobService) List() (*Response, error) {
	return s.readJob("/depots/api/v0.1/jobs/", true)
}

// View reads /depots/api/v0.1/job/view/{id} with no query, matching the published
// request. Its recorded array contains detailed locations and depots. This does
// not poll, start a simulation, or infer job completion from an HTTP success.
func (s *JobService) View(id string) (*Response, error) {
	return s.readJobID("/depots/api/v0.1/job/view/", id, false)
}

// Download reads /depots/api/v0.1/job/download/{id} with no query, matching the
// published request. It returns bytes and headers, including binary workbook
// content, without parsing the body, writing a file or following redirects.
func (s *JobService) Download(id string) (*Response, error) {
	return s.readJobID("/depots/api/v0.1/job/download/", id, false)
}

// GetChannel retrieves the depot channel metadata as returned by the apps host.
func (s *JobService) GetChannel() (*Response, error) {
	return s.readJob("/depots/api/v0.1/channel/", false)
}

// GetDocumentation retrieves the depot API description from /depots/docs/.
func (s *JobService) GetDocumentation() (*Response, error) {
	return s.readJob("/depots/docs/", false)
}

// GetDepotRoutes reads the route collection for a depot identified by id.
func (s *JobService) GetDepotRoutes(id string) (*Response, error) {
	if id == "" || id == "." || id == ".." {
		return nil, errors.New("depots: a depot ID is required")
	}
	return s.readJob("/depots/api/v0.1/routes/"+url.PathEscape(id), true)
}

func (s *JobService) readJobID(prefix, id string, authenticate bool) (*Response, error) {
	if id == "" || id == "." || id == ".." {
		return nil, errors.New("depots: a job ID is required")
	}
	return s.readJob(prefix+url.PathEscape(id), authenticate)
}

type jobRequestError struct{ cause error }

func (err *jobRequestError) Error() string { return "depots: job request failed" }
func (err *jobRequestError) Unwrap() error { return err.cause }
func (err *jobRequestError) Timeout() bool {
	var timeout interface{ Timeout() bool }
	return errors.As(err.cause, &timeout) && timeout.Timeout()
}

func (s *JobService) readJob(path string, authenticate bool) (*Response, error) {
	if authenticate && s.Client.APIKey == "" {
		return nil, errors.New("depots: an API key is required for this job read")
	}
	request, err := http.NewRequest(http.MethodGet, s.Client.BaseURL+path, nil)
	if err != nil {
		return nil, &jobRequestError{cause: err}
	}
	if authenticate {
		request.URL.RawQuery = "api_key=" + url.QueryEscape(s.Client.APIKey)
	}
	return doDepotRequest(s.Client.Client, request)
}

func doDepotRequest(configured *http.Client, request *http.Request) (*Response, error) {
	client := *configured
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := client.Do(request)
	if err != nil {
		return nil, &jobRequestError{cause: err}
	}
	defer response.Body.Close()
	result := &Response{StatusCode: response.StatusCode, Header: response.Header.Clone()}
	result.Body, err = io.ReadAll(response.Body)
	if err != nil {
		return result, &jobRequestError{cause: err}
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return result, route4me.InvalidStatusCode
	}
	return result, nil
}
