package telematics

import (
	"errors"
	"io"
	"net/http"
	"net/url"
)

// GatewayResponse retains an HTTP response without imposing a provider schema.
// Body preserves exact vehicle fields, numeric text, locations and acknowledgment
// details; Header is a copy. Do not log responses that contain account data.
// A 2xx status indicates HTTP success only. Other statuses return both this
// response and an HTTPError. Read failures preserve partial bytes and their cause.
type GatewayResponse struct {
	StatusCode int
	Header     http.Header
	Body       []byte
}

// GetVehicles reads GET /api/connections/{connection_token}/vehicles. The
// published response is a bare vehicle array with provider-specific fields;
// the returned bytes are not decoded or converted to another vehicle model.
func (s *GatewayService) GetVehicles(connectionToken string) (*GatewayResponse, error) {
	return s.gatewayVehicleRequest(connectionToken, "/vehicles")
}

// GetVehicleLocations reads GET /api/connections/{connection_token}/vehicles/locations.
// The published response is a bare location array. Field spelling, coordinates,
// timestamps and custom data are retained as received, without polling.
func (s *GatewayService) GetVehicleLocations(connectionToken string) (*GatewayResponse, error) {
	return s.gatewayVehicleRequest(connectionToken, "/vehicles/locations")
}

// ResyncVehicles submits GET /api/connections/{connection_token}/vehicles/resync.
// Despite its GET method, this requests a resynchronization. The response is an
// acknowledgment, not proof that synchronization has completed. No retry,
// redirect, status polling or subsequent vehicle/location request is performed.
func (s *GatewayService) ResyncVehicles(connectionToken string) (*GatewayResponse, error) {
	return s.gatewayVehicleRequest(connectionToken, "/vehicles/resync")
}

// These operations use only the existing API token in the query, an escaped
// connection token in the path, and no body. A private client copy retains the
// configured transport and timeout while refusing redirects for all three calls.
func (s *GatewayService) gatewayVehicleRequest(connectionToken, suffix string) (*GatewayResponse, error) {
	if s.apiToken == "" {
		return nil, errors.New("telematics: API token is required")
	}
	if connectionToken == "" || connectionToken == "." || connectionToken == ".." {
		return nil, errors.New("telematics: a connection token path segment is required")
	}
	request, err := http.NewRequest(http.MethodGet, s.baseURL+"/api/connections/"+url.PathEscape(connectionToken)+suffix, nil)
	if err != nil {
		return nil, &connectionRequestError{cause: err}
	}
	request.URL.RawQuery = url.Values{"api_token": {s.apiToken}}.Encode()
	request.Header.Set("Accept", "application/json")
	return s.gatewayResponse(request)
}

// gatewayResponse preserves raw gateway replies for connection and info reads.
func (s *GatewayService) gatewayResponse(request *http.Request) (*GatewayResponse, error) {
	client := *s.Client
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := client.Do(request)
	if err != nil {
		return nil, &connectionRequestError{cause: err}
	}
	defer response.Body.Close()
	result := &GatewayResponse{StatusCode: response.StatusCode, Header: response.Header.Clone()}
	result.Body, err = io.ReadAll(response.Body)
	if err != nil {
		return result, &connectionRequestError{cause: err}
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return result, &HTTPError{StatusCode: response.StatusCode, Body: result.Body}
	}
	return result, nil
}
