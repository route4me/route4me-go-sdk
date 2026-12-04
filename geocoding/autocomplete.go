package geocoding

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
)

// Autocomplete retrieves address suggestions from GET /autocomplete.php.
// Both include flags are sent explicitly as true or false. The address is
// encoded as one query value, including any whitespace or empty input.
// Results retain their order and all fields, including exact numbers, nullable
// account fields, bounding boxes and different coordinate representations.
// An empty result array stays non-nil; a JSON null response is nil.
//
// NewService selects the published API host. Custom base URLs, transports and
// timeouts are retained. Redirects are returned as HTTP errors without changing
// the caller's HTTP client. Existing geocoder and Rapid requests are unchanged.
func (s *Service) Autocomplete(address string, includeAddressBook, includeOrders bool) ([]GeocodeResult, error) {
	request, err := http.NewRequest(http.MethodGet, s.Client.BaseURL+"/autocomplete.php", nil)
	if err != nil {
		return nil, &geocoderRequestError{cause: err}
	}
	request.URL.RawQuery = url.Values{
		"api_key":        {s.Client.APIKey},
		"address":        {address},
		"include_ab":     {strconv.FormatBool(includeAddressBook)},
		"include_orders": {strconv.FormatBool(includeOrders)},
	}.Encode()
	request.Header.Set("Accept", "application/json")
	client := *s.Client.Client
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := client.Do(request)
	if err != nil {
		return nil, &geocoderRequestError{cause: err}
	}
	defer response.Body.Close()
	data, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, &geocoderRequestError{cause: err}
	}
	if response.StatusCode != http.StatusOK {
		return nil, &HTTPError{StatusCode: response.StatusCode, Body: data}
	}
	var results []GeocodeResult
	if err := json.Unmarshal(data, &results); err != nil {
		return nil, &geocoderRequestError{cause: err}
	}
	return results, nil
}
