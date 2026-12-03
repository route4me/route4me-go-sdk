package customers

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/route4me/route4me-go-sdk"
)

// BaseURL is the host and API prefix for Route4Me v5 customer operations.
const BaseURL = "https://wh.route4me.com/modules"

const customersEndpoint = "/api/v5.0/customers"

// Service manages customers through its configured Route4Me client.
type Service struct {
	Client *route4me.Client
}

// HTTPError retains an unsuccessful customer response for caller inspection.
type HTTPError struct {
	StatusCode int
	Body       []byte
}

// Error reports the HTTP status without exposing response contents.
func (err *HTTPError) Error() string {
	return fmt.Sprintf("customers: unexpected HTTP status %d", err.StatusCode)
}

// Unwrap supports errors.Is with the client's existing status error.
func (err *HTTPError) Unwrap() error {
	return route4me.InvalidStatusCode
}

// NewService creates a customer service using the default timeout and v5 host.
func NewService(APIKey string) *Service {
	return NewServiceWithOptions(APIKey, route4me.DefaultTimeout, BaseURL)
}

// NewServiceWithOptions creates a customer service with the given client settings.
func NewServiceWithOptions(APIKey string, timeout time.Duration, baseURL string) *Service {
	return &Service{Client: route4me.NewClientWithOptions(APIKey, timeout, baseURL)}
}

func (s *Service) do(method, endpoint string, input, output interface{}, successCodes ...int) error {
	body, status, err := s.Client.DoNoDecodeWithStatus(method, endpoint, input)
	if err != nil && (status == 0 || err != route4me.InvalidStatusCode) {
		return err
	}
	for _, code := range successCodes {
		if status == code {
			if output == nil {
				return nil
			}
			return json.Unmarshal(body, output)
		}
	}
	return &HTTPError{StatusCode: status, Body: body}
}

func customerPath(id string) (string, error) {
	if id == "" {
		return "", errors.New("customer ID must not be empty")
	}
	return customersEndpoint + "/" + url.PathEscape(id), nil
}

// Create creates a customer and returns its response resource.
func (s *Service) Create(request *Request) (*Customer, error) {
	if request == nil {
		return nil, errors.New("customer request must not be nil")
	}
	var response Customer
	if err := s.do(http.MethodPost, customersEndpoint, request, &response, http.StatusOK, http.StatusCreated); err != nil {
		return nil, err
	}
	return &response, nil
}

// Get retrieves the customer with the given ID.
func (s *Service) Get(id string) (*Customer, error) {
	endpoint, err := customerPath(id)
	if err != nil {
		return nil, err
	}
	var response Customer
	if err := s.do(http.MethodGet, endpoint, nil, &response, http.StatusOK); err != nil {
		return nil, err
	}
	return &response, nil
}

// Update updates the customer with the given ID and returns its response resource.
func (s *Service) Update(id string, request *Request) (*Customer, error) {
	endpoint, err := customerPath(id)
	if err != nil {
		return nil, err
	}
	if request == nil {
		return nil, errors.New("customer request must not be nil")
	}
	var response Customer
	if err := s.do(http.MethodPut, endpoint, request, &response, http.StatusOK); err != nil {
		return nil, err
	}
	return &response, nil
}

// Delete deletes the customer with the given ID, accepting an empty 204 response.
func (s *Service) Delete(id string) error {
	endpoint, err := customerPath(id)
	if err != nil {
		return err
	}
	return s.do(http.MethodDelete, endpoint, &struct{}{}, nil, http.StatusOK, http.StatusNoContent)
}

type listResponse struct {
	Items []ListItem `json:"items"`
}

// List retrieves a page of customers using a JSON request to the list endpoint.
// A nil query sends an empty object and lets the API choose its defaults.
func (s *Service) List(query *ListQuery) ([]ListItem, error) {
	if query == nil {
		query = &ListQuery{}
	}
	var response listResponse
	if err := s.do(http.MethodPost, customersEndpoint+"/list", query, &response, http.StatusOK); err != nil {
		return nil, err
	}
	return response.Items, nil
}
