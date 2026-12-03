package algos

import (
	"net/http"
	"time"

	"github.com/route4me/route4me-go-sdk"
)

// BaseURL is the Route4Me OA API host used by the system algorithm directory.
const BaseURL = "https://oa.route4me.com"

const algosEndpoint = "/api/v1/algos/"

// Service lists system algorithms through its configured Route4Me client.
type Service struct {
	Client *route4me.Client
}

// NewService creates an OA algorithm service with the default host and timeout.
func NewService(apiKey string) *Service {
	return NewServiceWithOptions(apiKey, route4me.DefaultTimeout, BaseURL)
}

// NewServiceWithOptions selects the API host and HTTP timeout.
func NewServiceWithOptions(apiKey string, timeout time.Duration, baseURL string) *Service {
	return &Service{Client: route4me.NewClientWithOptions(apiKey, timeout, baseURL)}
}

// GetAll retrieves the system algorithm directory.
func (s *Service) GetAll() ([]Algorithm, error) {
	var response struct {
		Data []Algorithm `json:"data"`
	}
	err := s.Client.Do(http.MethodGet, algosEndpoint, nil, &response)
	return response.Data, err
}
