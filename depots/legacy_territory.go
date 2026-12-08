package depots

import (
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/route4me/route4me-go-sdk"
)

// LegacyTerritoryService submits territory creation requests to the legacy depot API.
type LegacyTerritoryService struct {
	Client *route4me.Client
}

// NewLegacyTerritoryService selects the published territory creation host.
func NewLegacyTerritoryService(apiKey string) *LegacyTerritoryService {
	return &LegacyTerritoryService{
		Client: route4me.NewClientWithOptions(apiKey, route4me.DefaultTimeout, "https://route4me.com"),
	}
}

// Create submits vendors and stores as multipart text and returns the raw response.
// A nil stores pointer omits the field. A non-nil pointer sends its exact value.
// The published example sends vendors alone, although its field list also requires
// stores. The service determines whether the submitted fields create a territory.
func (s *LegacyTerritoryService) Create(vendors string, stores *string) (*Response, error) {
	if s.Client.APIKey == "" {
		return nil, errors.New("depots: an API key is required")
	}
	if strings.TrimSpace(vendors) == "" {
		return nil, errors.New("depots: vendors text is required")
	}
	path := s.Client.BaseURL + "/depot.php/territory/api/v1.0/territory/"
	request, err := newDepotFormRequest(http.MethodPost, path, "vendors", vendors, []depotFormField{{"stores", stores}})
	if err != nil {
		return nil, err
	}
	request.URL.RawQuery = url.Values{"api_key": {s.Client.APIKey}}.Encode()
	return doDepotRequest(s.Client.Client, request)
}
