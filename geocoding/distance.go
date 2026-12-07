package geocoding

import (
	"errors"
	"io"
	"net/http"
	"net/url"
)

// CalculateDistance sends start and end unchanged as address strings to the
// legacy distance endpoint. A successful HTTP reply may contain a number or
// a service diagnostic. The returned bytes preserve either form without
// assigning distance units. HTTPError retains the body of an HTTP failure.
func (s *Service) CalculateDistance(start, end string) ([]byte, error) {
	if start == "" || end == "" || s.Client.APIKey == "" {
		return nil, errors.New("geocoding: distance requires a start, an end and an API key")
	}
	req, err := http.NewRequest(http.MethodGet, s.Client.BaseURL+"/api/distance.php", nil)
	if err != nil {
		return nil, &geocoderRequestError{cause: err}
	}
	req.URL.RawQuery = url.Values{
		"api_key": {s.Client.APIKey},
		"start":   {start},
		"end":     {end},
	}.Encode()
	client := *s.Client.Client
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := client.Do(req)
	if err != nil {
		return nil, &geocoderRequestError{cause: err}
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return body, &geocoderRequestError{cause: err}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, &HTTPError{StatusCode: resp.StatusCode, Body: body}
	}
	return body, nil
}
