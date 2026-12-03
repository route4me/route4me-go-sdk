package vendors

import (
	"net/http"
	"time"

	"github.com/route4me/route4me-go-sdk"
)

// BaseURL is the Route4Me OA API host.
const BaseURL = "https://oa.route4me.com"

const vendorsEndpoint = "/api/v1/vendors"

// Service lists vendors through its configured Route4Me client.
type Service struct {
	Client *route4me.Client
}

// NewService creates an OA vendor service with the default timeout and host.
func NewService(APIKey string) *Service {
	return NewServiceWithOptions(APIKey, route4me.DefaultTimeout, BaseURL)
}

// NewServiceWithOptions creates an OA vendor service with the given client settings.
func NewServiceWithOptions(APIKey string, timeout time.Duration, baseURL string) *Service {
	return &Service{Client: route4me.NewClientWithOptions(APIKey, timeout, baseURL)}
}

type getAllResponse struct {
	Vendors []Vendor `json:"data"`
}

// GetAll retrieves all vendors from the OA vendor directory.
func (s *Service) GetAll() ([]Vendor, error) {
	response := &getAllResponse{}
	err := s.Client.Do(http.MethodGet, vendorsEndpoint, nil, response)
	return response.Vendors, err
}
