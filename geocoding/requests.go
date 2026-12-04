package geocoding

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/route4me/route4me-go-sdk"
)

// GeocoderBaseURL is the API host used by the published geocoder references.
const GeocoderBaseURL = "https://api.route4me.com"

// NewService creates a geocoder service with the API host and default timeout.
// Existing services initialized with a custom Client retain their settings.
func NewService(apiKey string) *Service {
	return NewServiceWithOptions(apiKey, route4me.DefaultTimeout, GeocoderBaseURL)
}

// NewServiceWithOptions uses the supplied timeout and base URL.
func NewServiceWithOptions(apiKey string, timeout time.Duration, baseURL string) *Service {
	return &Service{Client: route4me.NewClientWithOptions(apiKey, timeout, baseURL)}
}

// GeocodeResult retains every field of one geocoder result. Raw values preserve
// exact numeric text, quoted or numeric confidence, and the different bounding
// box and coordinate representations returned by the geocoder endpoints.
// Decode a selected field with json.Unmarshal when a typed value is needed.
type GeocodeResult map[string]json.RawMessage

// GetGeocodes uses GET /api/geocoder.php with addresses in the query. Supply an
// address for forward geocoding or a "latitude,longitude" string for reverse
// geocoding. Input is sent unchanged, including newlines and empty strings.
// It is the published GET variant; ForwardAddress and ReverseAddress keep their
// existing POST-query requests. An empty result array stays non-nil; null is nil.
func (s *Service) GetGeocodes(addresses string) ([]GeocodeResult, error) {
	request := &struct {
		Addresses *string `http:"addresses"`
	}{Addresses: &addresses}
	var results []GeocodeResult
	if err := s.Client.Do(http.MethodGet, geocoderEndpoint, request, &results); err != nil {
		return nil, err
	}
	return results, nil
}

// GeocodeAddress requests detailed matches from GET /api/address.php using
// address, detailed=true and format=json. The detailed result is an array.
func (s *Service) GeocodeAddress(address string) ([]GeocodeResult, error) {
	request := &struct {
		Address  *string `http:"address"`
		Detailed string  `http:"detailed"`
	}{Address: &address, Detailed: "true"}
	var results []GeocodeResult
	if err := s.Client.Do(http.MethodGet, "/api/address.php", request, &results); err != nil {
		return nil, err
	}
	return results, nil
}

// HTTPError retains an unsuccessful form-geocoder response without printing
// its potentially sensitive body in the error message.
type HTTPError struct {
	StatusCode int
	Body       []byte
}

func (err *HTTPError) Error() string { return fmt.Sprintf("geocoding: HTTP status %d", err.StatusCode) }
func (err *HTTPError) Unwrap() error { return route4me.InvalidStatusCode }

type geocoderRequestError struct{ cause error }

func (err *geocoderRequestError) Error() string { return "geocoding: HTTP request failed" }
func (err *geocoderRequestError) Unwrap() error { return err.cause }
func (err *geocoderRequestError) Timeout() bool {
	var timeout interface{ Timeout() bool }
	return errors.As(err.cause, &timeout) && timeout.Timeout()
}

// BatchGeocode sends newline-delimited addresses or coordinate pairs in an
// application/x-www-form-urlencoded POST to /api/geocoder.php. The form has
// addresses and strExportFormat=json; only api_key is added to the query.
// It uses the configured HTTP client without changing its transport or timeout.
// This is separate from the legacy rows-based ForwardBulk upload operation.
func (s *Service) BatchGeocode(addresses string) ([]GeocodeResult, error) {
	form := url.Values{"addresses": {addresses}, "strExportFormat": {"json"}}
	request, err := http.NewRequest(http.MethodPost, s.Client.BaseURL+geocoderEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, &geocoderRequestError{cause: err}
	}
	query := request.URL.Query()
	query.Add("api_key", s.Client.APIKey)
	request.URL.RawQuery = query.Encode()
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Accept", "application/json")
	response, err := s.Client.Client.Do(request)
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
