package depots

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
)

// GetTerritories retrieves one page from the apps-hosted depot territory
// collection. It sends the specified page verbatim as a decimal query value.
// Response retains the original body, headers and HTTP status.
func (s *JobService) GetTerritories(page uint64) (*Response, error) {
	if s.Client.APIKey == "" {
		return nil, errors.New("depots: an API key is required for depot territories")
	}
	request, err := http.NewRequest(http.MethodGet, s.Client.BaseURL+"/depots/territory/api/v1.0/territory/", nil)
	if err != nil {
		return nil, &jobRequestError{cause: err}
	}
	request.URL.RawQuery = url.Values{"api_key": {s.Client.APIKey}, "page": {strconv.FormatUint(page, 10)}}.Encode()
	return doDepotRequest(s.Client.Client, request)
}
