package tracking

import (
	"errors"
	"net/http"
	"time"

	"github.com/route4me/route4me-go-sdk"
)

// AssetService looks up routes by an asset query on the asset API host.
type AssetService struct {
	Client *route4me.Client
}

// NewAssetService creates an asset lookup service with the default timeout.
func NewAssetService(apiKey string) *AssetService {
	return NewAssetServiceWithOptions(apiKey, route4me.DefaultTimeout, "https://api.route4me.com")
}

// NewAssetServiceWithOptions creates an asset lookup service with a custom timeout and URL.
func NewAssetServiceWithOptions(apiKey string, timeout time.Duration, baseURL string) *AssetService {
	return &AssetService{Client: route4me.NewClientWithOptions(apiKey, timeout, baseURL)}
}

// FindRoute looks up a route using the asset query. It returns the original
// response bytes, including the response body accompanying an HTTP error.
func (s *AssetService) FindRoute(query string) ([]byte, error) {
	if query == "" {
		return nil, errors.New("tracking: an asset query is required")
	}
	input := &struct {
		Query string `http:"query"`
	}{Query: query}
	return s.Client.DoNoDecode(http.MethodGet, "/api/asset/find_route.php", input)
}
