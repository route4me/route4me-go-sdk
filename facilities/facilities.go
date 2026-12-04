package facilities

import (
	"bytes"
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
)

// BaseURL is the published v5 facilities host, including the modules prefix.
const BaseURL = "https://wh.route4me.com/modules"

const endpoint = "/api/v5.0/facilities"

// Service provides facility and facility-type operations.
type Service struct {
	Client *route4me.Client
}

// NewService creates a service without making a network request.
func NewService(apiKey string) *Service {
	return NewServiceWithOptions(apiKey, route4me.DefaultTimeout, BaseURL)
}

// NewServiceWithOptions selects the base URL and HTTP timeout.
func NewServiceWithOptions(apiKey string, timeout time.Duration, baseURL string) *Service {
	return &Service{Client: route4me.NewClientWithOptions(apiKey, timeout, baseURL)}
}

// ListOptions selects one page and optional filters. Nil fields are omitted;
// non-nil fields preserve zero and empty values. No pagination is automatic.
type ListOptions struct {
	Page           *int64
	PerPage        *int64
	Status         *int64
	FacilityTypeID *int64
	SearchQuery    *string
}

// Coordinates preserves the exact JSON coordinate numbers.
type Coordinates struct {
	Lat *json.Number `json:"lat,omitempty"`
	Lng *json.Number `json:"lng,omitempty"`
}

// FacilityType describes a type returned by the facilities API.
type FacilityType struct {
	ID    *json.Number `json:"facility_type_id"`
	Alias *string      `json:"facility_type_alias"`
}

// TypeRelation describes a facility's assigned type.
type TypeRelation struct {
	FacilityType
	IsDefault *bool `json:"is_default"`
}

// Facility is the published facility resource. Numeric IDs, timestamps and
// coordinates retain their JSON precision, including values wider than int64.
type Facility struct {
	ID           string         `json:"facility_id"`
	RootMemberID *json.Number   `json:"root_member_id"`
	Alias        *string        `json:"facility_alias"`
	Address      *string        `json:"address"`
	Coordinates  *Coordinates   `json:"coordinates"`
	Status       *json.Number   `json:"status"`
	Types        []TypeRelation `json:"facility_types"`
	CreatedAt    *json.Number   `json:"created_at"`
	UpdatedAt    *json.Number   `json:"updated_at"`
}

// Page retains the list's data and pagination metadata. URLs are returned as
// data and are never followed by this service.
type Page struct {
	Data        []Facility   `json:"data"`
	CurrentPage *json.Number `json:"current_page"`
	Total       *json.Number `json:"total"`
	PerPage     *json.Number `json:"per_page"`
	LastPage    *json.Number `json:"last_page"`
	NextPageURL *string      `json:"next_page_url"`
	PrevPageURL *string      `json:"prev_page_url"`
	From        *json.Number `json:"from"`
	To          *json.Number `json:"to"`
}

// TypeCollection is the facility-type list envelope.
type TypeCollection struct {
	Data []FacilityType `json:"data"`
}

// TypeAssignment contains only writable type-assignment fields.
type TypeAssignment struct {
	ID        int64 `json:"facility_type_id"`
	IsDefault *bool `json:"is_default,omitempty"`
}

// UpdateRequest contains only writable facility fields. Nil pointers omit a
// field; non-nil pointers send empty strings, zero or false explicitly. A pointer
// to an empty Types slice sends [], while a pointer to a nil slice sends null.
// Omitted fields and explicit values are interpreted by the server.
type UpdateRequest struct {
	Alias       *string           `json:"facility_alias,omitempty"`
	Address     *string           `json:"address,omitempty"`
	Coordinates *Coordinates      `json:"coordinates,omitempty"`
	Types       *[]TypeAssignment `json:"facility_types,omitempty"`
	Status      *int64            `json:"status,omitempty"`
}

// CreateRequest supplies the writable fields for creating a facility. Nil
// fields are omitted. The API validates which fields are required.
type CreateRequest UpdateRequest

// HTTPError retains an unexpected HTTP status and its response body.
type HTTPError struct {
	StatusCode int
	Body       []byte
}

func (err *HTTPError) Error() string {
	return fmt.Sprintf("facilities: HTTP status %d", err.StatusCode)
}
func (err *HTTPError) Unwrap() error { return route4me.InvalidStatusCode }

type requestError struct{ cause error }

func (err *requestError) Error() string { return "facilities: request failed" }
func (err *requestError) Unwrap() error { return err.cause }
func (err *requestError) Timeout() bool {
	var timeout interface{ Timeout() bool }
	return errors.As(err.cause, &timeout) && timeout.Timeout()
}

func facilityPath(id string) (string, error) {
	if strings.TrimSpace(id) == "" || id == "." || id == ".." {
		return "", errors.New("facilities: a facility ID is required")
	}
	return endpoint + "/" + url.PathEscape(id), nil
}

// Get retrieves one facility by ID.
func (s *Service) Get(id string) (*Facility, error) {
	path, err := facilityPath(id)
	if err != nil {
		return nil, err
	}
	var result *Facility
	if err := s.request(http.MethodGet, path, nil, nil, &result); err != nil {
		return nil, err
	}
	return result, nil
}

// List retrieves one facility page with optional filters.
func (s *Service) List(options *ListOptions) (*Page, error) {
	query := url.Values{}
	if options != nil {
		for key, value := range map[string]*int64{
			"page": options.Page, "per_page": options.PerPage,
			"status": options.Status, "facility_type_id": options.FacilityTypeID,
		} {
			if value != nil {
				query.Set(key, strconv.FormatInt(*value, 10))
			}
		}
		if options.SearchQuery != nil {
			query.Set("search_query", *options.SearchQuery)
		}
	}
	var result *Page
	if err := s.request(http.MethodGet, endpoint, query, nil, &result); err != nil {
		return nil, err
	}
	return result, nil
}

// GetType retrieves a facility type by its positive integer ID.
func (s *Service) GetType(id int64) (*FacilityType, error) {
	if id <= 0 {
		return nil, errors.New("facilities: a positive facility type ID is required")
	}
	var result *FacilityType
	if err := s.request(http.MethodGet, endpoint+"/types/"+strconv.FormatInt(id, 10), nil, nil, &result); err != nil {
		return nil, err
	}
	return result, nil
}

// ListTypes retrieves the facility-type collection.
func (s *Service) ListTypes() (*TypeCollection, error) {
	var result *TypeCollection
	if err := s.request(http.MethodGet, endpoint+"/types", nil, nil, &result); err != nil {
		return nil, err
	}
	return result, nil
}

// Create posts a new facility and returns the facility resource in the response.
func (s *Service) Create(input *CreateRequest) (*Facility, error) {
	if input == nil {
		return nil, errors.New("facilities: a create request is required")
	}
	var result *Facility
	if err := s.request(http.MethodPost, endpoint, nil, input, &result); err != nil {
		return nil, err
	}
	return result, nil
}

// Update sends a JSON PUT for the facility ID and returns the updated resource.
// A nil request is rejected; an explicitly empty request sends {}.
func (s *Service) Update(id string, input *UpdateRequest) (*Facility, error) {
	path, err := facilityPath(id)
	if err != nil {
		return nil, err
	}
	if input == nil {
		return nil, errors.New("facilities: an update request is required")
	}
	var result *Facility
	if err := s.request(http.MethodPut, path, nil, input, &result); err != nil {
		return nil, err
	}
	return result, nil
}

// Delete deletes the facility at the supplied ID. The published response is an
// array, which may be empty; no echoed facility is required for success.
func (s *Service) Delete(id string) ([]Facility, error) {
	path, err := facilityPath(id)
	if err != nil {
		return nil, err
	}
	var result []Facility
	if err := s.request(http.MethodDelete, path, nil, nil, &result); err != nil {
		return nil, err
	}
	return result, nil
}

// Match the reference SDK's 2xx acceptance and then decode its published JSON
// shape. Empty or malformed success bodies remain errors. Copying the HTTP
// client preserves caller settings while exposing redirects without following
// them. The service does not retry, poll, or fetch subsequent pages.
func (s *Service) request(method, path string, query url.Values, input, output interface{}) error {
	if s.Client.APIKey == "" {
		return errors.New("facilities: an API key is required")
	}
	var body io.Reader
	if input != nil {
		data, err := json.Marshal(input)
		if err != nil {
			return &requestError{cause: err}
		}
		body = bytes.NewReader(data)
	}
	request, err := http.NewRequest(method, s.Client.BaseURL+path, body)
	if err != nil {
		return &requestError{cause: err}
	}
	request.URL.RawQuery = facilityQuery(s.Client.APIKey, query)
	request.Header.Set("Accept", "application/json")
	if input != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	client := *s.Client.Client
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := client.Do(request)
	if err != nil {
		return &requestError{cause: err}
	}
	defer response.Body.Close()
	data, err := io.ReadAll(response.Body)
	if err != nil {
		return &requestError{cause: err}
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return &HTTPError{StatusCode: response.StatusCode, Body: data}
	}
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		// A null deletion result follows the reference array decoder. Object
		// methods require an actual resource or collection object.
		if _, array := output.(*[]Facility); !array {
			return errors.New("facilities: expected a JSON object")
		}
	}
	if err := json.Unmarshal(data, output); err != nil {
		return &requestError{cause: err}
	}
	return nil
}

func facilityQuery(apiKey string, query url.Values) string {
	if len(query) == 0 {
		return "api_key=" + url.QueryEscape(apiKey)
	}
	query.Set("api_key", apiKey)
	return query.Encode()
}
