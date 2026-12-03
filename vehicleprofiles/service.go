package vehicleprofiles

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/route4me/route4me-go-sdk"
)

// BaseURL is the public API v5 host used by vehicle profiles.
const BaseURL = "https://wh.route4me.com/modules"

const endpoint = "/api/v5.0/vehicle-profiles"

// Service reads and writes vehicle profiles using its configured client.
type Service struct {
	Client *route4me.Client
}

// NewService creates a vehicle profile service with the default timeout and host.
func NewService(apiKey string) *Service {
	return NewServiceWithOptions(apiKey, route4me.DefaultTimeout, BaseURL)
}

// NewServiceWithOptions creates a vehicle profile service with a custom host.
func NewServiceWithOptions(apiKey string, timeout time.Duration, baseURL string) *Service {
	return &Service{Client: route4me.NewClientWithOptions(apiKey, timeout, baseURL)}
}

// HTTPError retains the status and body of an unexpected HTTP response.
type HTTPError struct {
	StatusCode int
	Body       []byte
}

func (err *HTTPError) Error() string {
	return fmt.Sprintf("vehicleprofiles: HTTP %d", err.StatusCode)
}

// Unwrap preserves the shared client's invalid-status error classification.
func (err *HTTPError) Unwrap() error {
	return route4me.InvalidStatusCode
}

func (service *Service) request(method, path string, input, output interface{}) error {
	body, status, err := service.Client.DoNoDecodeWithStatus(method, path, input)
	if err != nil && err != route4me.InvalidStatusCode {
		return err
	}
	if status != http.StatusOK {
		return &HTTPError{StatusCode: status, Body: body}
	}
	return json.Unmarshal(body, output)
}

func profilePath(id int64) (string, error) {
	if id <= 0 {
		return "", errors.New("vehicleprofiles: profile ID must be positive")
	}
	return endpoint + "/" + strconv.FormatInt(id, 10), nil
}

// List retrieves profiles and any pagination metadata returned by the server.
func (service *Service) List(query *Query) (*ListResponse, error) {
	var input interface{}
	if query != nil {
		input = query
	}
	response := &ListResponse{}
	if err := service.request(http.MethodGet, endpoint, input, response); err != nil {
		return nil, err
	}
	return response, nil
}

// Get retrieves one profile by its integer identifier.
func (service *Service) Get(id int64) (*Profile, error) {
	path, err := profilePath(id)
	if err != nil {
		return nil, err
	}
	response := &Profile{}
	if err := service.request(http.MethodGet, path, nil, response); err != nil {
		return nil, err
	}
	return response, nil
}

// Create creates a profile from the supplied non-nil fields.
func (service *Service) Create(profile *Profile) (*Profile, error) {
	if profile == nil {
		return nil, errors.New("vehicleprofiles: profile is required")
	}
	response := &Profile{}
	if err := service.request(http.MethodPost, endpoint, profile, response); err != nil {
		return nil, err
	}
	return response, nil
}

// Update changes only the supplied non-nil profile fields.
func (service *Service) Update(id int64, profile *Profile) (*Profile, error) {
	path, err := profilePath(id)
	if err != nil {
		return nil, err
	}
	if profile == nil {
		return nil, errors.New("vehicleprofiles: profile is required")
	}
	response := &Profile{}
	if err := service.request(http.MethodPatch, path, profile, response); err != nil {
		return nil, err
	}
	return response, nil
}

// Delete removes a profile and returns the documented deleted-profile response.
func (service *Service) Delete(id int64) (*Profile, error) {
	path, err := profilePath(id)
	if err != nil {
		return nil, err
	}
	response := &Profile{}
	if err := service.request(http.MethodDelete, path, &struct{}{}, response); err != nil {
		return nil, err
	}
	return response, nil
}
