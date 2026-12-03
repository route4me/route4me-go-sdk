package telematics

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/route4me/route4me-go-sdk"
)

// ConnectionErrorsBaseURL is the host that serves the telematics connection error log.
const ConnectionErrorsBaseURL = "https://production-api-telematics.route4me.com"

// ConnectionErrorsService reads the error log with a registered telematics API token.
type ConnectionErrorsService struct {
	Client   *http.Client
	baseURL  string
	apiToken string
}

// NewConnectionErrorsService creates a service using the telematics log host.
func NewConnectionErrorsService(apiToken string) *ConnectionErrorsService {
	return NewConnectionErrorsServiceWithOptions(apiToken, route4me.DefaultTimeout, ConnectionErrorsBaseURL)
}

// NewConnectionErrorsServiceWithOptions creates a service with a custom timeout and base URL.
func NewConnectionErrorsServiceWithOptions(apiToken string, timeout time.Duration, baseURL string) *ConnectionErrorsService {
	return &ConnectionErrorsService{Client: &http.Client{Timeout: timeout}, baseURL: baseURL, apiToken: apiToken}
}

// ConnectionErrorsQuery selects one page of the log. Nil fields use the API defaults.
type ConnectionErrorsQuery struct {
	Page  *int
	Limit *int
}

// ConnectionErrorRecord contains one diagnostic record. Request, response, log
// and connection details may contain sensitive values.
type ConnectionErrorRecord struct {
	ID           int64       `json:"id"`
	UserID       int64       `json:"user_id"`
	ConnectionID int64       `json:"connection_id"`
	Type         string      `json:"type"`
	Input        string      `json:"input"`
	HTTPCode     int         `json:"http_code"`
	Request      string      `json:"request"`
	Response     string      `json:"response"`
	Error        string      `json:"error"`
	IsError      int         `json:"is_error"`
	VerboseLog   string      `json:"verbose_log"`
	CreatedAt    string      `json:"created_at"`
	UpdatedAt    string      `json:"updated_at"`
	Connection   *Connection `json:"connection"`
}

// ConnectionErrorsPage contains log entries and pagination metadata. The API
// can return null for positions and links when a page has no entries or neighbor.
type ConnectionErrorsPage struct {
	CurrentPage int                     `json:"current_page"`
	Data        []ConnectionErrorRecord `json:"data"`
	From        *int                    `json:"from"`
	LastPage    int                     `json:"last_page"`
	NextPageURL *string                 `json:"next_page_url"`
	Path        string                  `json:"path"`
	PerPage     int                     `json:"per_page"`
	PrevPageURL *string                 `json:"prev_page_url"`
	To          *int                    `json:"to"`
	Total       int                     `json:"total"`
}

// List returns a single page of connection errors. A nil query requests the default page.
func (s *ConnectionErrorsService) List(query *ConnectionErrorsQuery) (*ConnectionErrorsPage, error) {
	if s.apiToken == "" {
		return nil, errors.New("telematics: API token is required")
	}
	request, err := http.NewRequest(http.MethodGet, s.baseURL+"/api/errors", nil)
	if err != nil {
		return nil, err
	}
	params := request.URL.Query()
	params.Set("api_token", s.apiToken)
	if query != nil {
		if query.Page != nil {
			params.Set("page", strconv.Itoa(*query.Page))
		}
		if query.Limit != nil {
			params.Set("limit", strconv.Itoa(*query.Limit))
		}
	}
	request.URL.RawQuery = params.Encode()
	var page ConnectionErrorsPage
	if err := doConnectionRequest(s.Client, request, &page); err != nil {
		return nil, err
	}
	return &page, nil
}
