package telematics

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/utils"
)

const (
	// ConnectionBaseURL is the host used by the legacy v4 connection API.
	ConnectionBaseURL   = "https://api.route4me.com"
	connectionsEndpoint = "/api.v4/telematics/connections.php"
	registerEndpoint    = "/api.v4/telematics/register.php"
)

// ConnectionService manages legacy v4 telematics connections on the main API.
// It is separate from TelematicsService, which uses the vendor catalog host.
type ConnectionService struct {
	Client *route4me.Client
}

// NewConnectionService creates a legacy v4 connection service.
func NewConnectionService(apiKey string) *ConnectionService {
	return NewConnectionServiceWithOptions(apiKey, route4me.DefaultTimeout, ConnectionBaseURL)
}

// NewConnectionServiceWithOptions selects the API host and HTTP timeout.
func NewConnectionServiceWithOptions(apiKey string, timeout time.Duration, baseURL string) *ConnectionService {
	return &ConnectionService{Client: route4me.NewClientWithOptions(apiKey, timeout, baseURL)}
}

// HTTPError preserves a complete unsuccessful connection API response.
// Its message excludes response contents, which can contain credentials.
type HTTPError struct {
	StatusCode int
	Body       []byte
}

func (err *HTTPError) Error() string {
	return fmt.Sprintf("telematics: HTTP status %d", err.StatusCode)
}

func (err *HTTPError) Unwrap() error { return route4me.InvalidStatusCode }

type connectionRequestError struct{ cause error }

func (err *connectionRequestError) Error() string { return "telematics: HTTP request failed" }
func (err *connectionRequestError) Unwrap() error { return err.cause }
func (err *connectionRequestError) Timeout() bool {
	var timeout interface{ Timeout() bool }
	return errors.As(err.cause, &timeout) && timeout.Timeout()
}
func (err *connectionRequestError) Temporary() bool {
	var temporary interface{ Temporary() bool }
	return errors.As(err.cause, &temporary) && temporary.Temporary()
}

// RegisterMember registers a member and returns the API token used by the
// connection operations. Treat the returned token as a credential.
func (s *ConnectionService) RegisterMember(memberID int64) (*MemberRegistration, error) {
	if memberID <= 0 {
		return nil, errors.New("member ID must be positive")
	}
	response := &MemberRegistration{}
	err := s.do(http.MethodGet, registerEndpoint, url.Values{"member_id": []string{strconv.FormatInt(memberID, 10)}}, nil, response)
	return response, err
}

// List retrieves legacy v4 connections using a registered member's API token.
func (s *ConnectionService) List(apiToken string) ([]Connection, error) {
	if apiToken == "" {
		return nil, errors.New("API token is required")
	}
	var response []Connection
	err := s.do(http.MethodGet, connectionsEndpoint, connectionQuery(apiToken, ""), nil, &response)
	return response, err
}

// Get retrieves a connection by its token.
func (s *ConnectionService) Get(apiToken, connectionToken string) (*Connection, error) {
	return s.connection(http.MethodGet, apiToken, connectionToken, nil)
}

// Create registers a connection from form-encoded vendor settings.
func (s *ConnectionService) Create(apiToken string, parameters *ConnectionParameters) (*Connection, error) {
	return s.connection(http.MethodPost, apiToken, "", parameters)
}

// Update changes the supplied connection settings. Nil fields are omitted;
// non-nil pointers explicitly send empty, false, and zero values.
func (s *ConnectionService) Update(apiToken, connectionToken string, parameters *ConnectionParameters) (*Connection, error) {
	return s.connection(http.MethodPut, apiToken, connectionToken, parameters)
}

// Delete removes a connection and returns the API's connection response.
func (s *ConnectionService) Delete(apiToken, connectionToken string) (*Connection, error) {
	return s.connection(http.MethodDelete, apiToken, connectionToken, nil)
}

// apiTokenQuery encodes the complete query for endpoints with just api_token.
func apiTokenQuery(token string) string {
	return "api_token=" + url.QueryEscape(token)
}

func connectionQuery(apiToken, connectionToken string) url.Values {
	query := url.Values{"api_token": []string{apiToken}}
	if connectionToken != "" {
		query.Set("connection_token", connectionToken)
	}
	return query
}

func (s *ConnectionService) connection(method, apiToken, connectionToken string, parameters *ConnectionParameters) (*Connection, error) {
	if apiToken == "" {
		return nil, errors.New("API token is required")
	}
	if method != http.MethodPost && connectionToken == "" {
		return nil, errors.New("connection token is required")
	}
	var form url.Values
	if method == http.MethodPost || method == http.MethodPut {
		if parameters == nil {
			return nil, errors.New("connection parameters are required")
		}
		form = utils.StructToURLValues("form", parameters)
	}
	response := &Connection{}
	err := s.do(method, connectionsEndpoint, connectionQuery(apiToken, connectionToken), form, response)
	return response, err
}

// The legacy connection API requires URL-encoded forms. The shared client uses
// JSON or multipart bodies, so this helper retains its configured HTTP client
// and timeout while selecting the documented connection encoding.
func (s *ConnectionService) do(method, endpoint string, query, form url.Values, out interface{}) error {
	endpointURL, err := url.Parse(s.Client.BaseURL + endpoint)
	if err != nil {
		return err
	}
	params := endpointURL.Query()
	for key, values := range query {
		for _, value := range values {
			params.Add(key, value)
		}
	}
	params.Add("api_key", s.Client.APIKey)
	params.Add("format", "json")
	endpointURL.RawQuery = params.Encode()
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	request, err := http.NewRequest(method, endpointURL.String(), body)
	if err != nil {
		return err
	}
	if form != nil {
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	return doConnectionRequest(s.Client.Client, request, out)
}

func doConnectionRequest(client *http.Client, request *http.Request, out interface{}) error {
	response, err := client.Do(request)
	if err != nil {
		return &connectionRequestError{cause: err}
	}
	defer response.Body.Close()
	data, err := io.ReadAll(response.Body)
	if err != nil {
		return err
	}
	if response.StatusCode != http.StatusOK {
		return &HTTPError{StatusCode: response.StatusCode, Body: data}
	}
	return json.Unmarshal(data, out)
}
