package routing

import (
	"time"

	"github.com/route4me/route4me-go-sdk"
)

// V5BaseURL is the published host and base path for API v5 routes.
const V5BaseURL = "https://wh.route4me.com/modules"

// V5Service provides API v5 route resources. Legacy v4 methods remain on Service.
type V5Service struct {
	Client *route4me.Client
}

// NewV5Service creates a route service with the API v5 host and default timeout.
func NewV5Service(apiKey string) *V5Service {
	return NewV5ServiceWithOptions(apiKey, route4me.DefaultTimeout, V5BaseURL)
}

// NewV5ServiceWithOptions uses the supplied timeout and base URL.
func NewV5ServiceWithOptions(apiKey string, timeout time.Duration, baseURL string) *V5Service {
	return &V5Service{Client: route4me.NewClientWithOptions(apiKey, timeout, baseURL)}
}
