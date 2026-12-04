package telematics

import (
	"errors"
	"net/http"
	"net/url"
)

// GetVehicleInfo reads GET /api/info/vehicle/{vehicle_id}, independently of the
// connection-scoped GetVehicles operation. The published response is an object;
// provider fields, nullable values, exact numeric text and timestamps remain raw.
func (s *GatewayService) GetVehicleInfo(vehicleID string) (*GatewayResponse, error) {
	return s.gatewayVehicleInfo(vehicleID, "")
}

// GetVehicleTracking reads GET /api/info/vehicle/{vehicle_id}/track. Its published
// response is an array of timestamp/latitude/longitude/speed objects. Array order,
// precision and unknown fields are retained; no polling or filtering is added.
func (s *GatewayService) GetVehicleTracking(vehicleID string) (*GatewayResponse, error) {
	return s.gatewayVehicleInfo(vehicleID, "/track")
}

// GetVehiclesInfo reads GET /api/info/vehicles. The published response is a bare
// array, retained as received. This makes one request, without registration,
// synchronization, pagination, or calls to the individual-vehicle endpoint.
func (s *GatewayService) GetVehiclesInfo() (*GatewayResponse, error) {
	return s.gatewayInfoRequest("/api/info/vehicles")
}

func (s *GatewayService) gatewayVehicleInfo(vehicleID, suffix string) (*GatewayResponse, error) {
	if vehicleID == "" || vehicleID == "." || vehicleID == ".." {
		return nil, errors.New("telematics: a vehicle ID path segment is required")
	}
	return s.gatewayInfoRequest("/api/info/vehicle/" + url.PathEscape(vehicleID) + suffix)
}

// The cURL examples send Accept: text/html while their saved replies and the
// schemas describe JSON. Prefer JSON while accepting the published HTML media
// type; retain either body without decoding or a fallback request. Existing
// connection operations keep their application/json header. Only api_token is
// sent in the query. The configured host, timeout and transport are preserved;
// the shared response helper refuses redirects on a private client copy.
func (s *GatewayService) gatewayInfoRequest(path string) (*GatewayResponse, error) {
	if s.apiToken == "" {
		return nil, errors.New("telematics: API token is required")
	}
	request, err := http.NewRequest(http.MethodGet, s.baseURL+path, nil)
	if err != nil {
		return nil, &connectionRequestError{cause: err}
	}
	request.URL.RawQuery = "api_token=" + url.QueryEscape(s.apiToken)
	request.Header.Set("Accept", "application/json, text/html;q=0.9")
	return s.gatewayResponse(request)
}
