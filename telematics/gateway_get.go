package telematics

import (
	"errors"
	"net/http"
	"net/url"
)

// GetByToken reads one gateway connection from /api/connections/{token}.
// The connection token is escaped as one path segment; only the service's API
// token is sent in the query. Empty and dot-only path segments are rejected.
// A null response returns nil. No authentication or registration is performed.
// Error messages omit credentials; inspect wrapped errors or HTTPError.Body
// only in contexts where credential-bearing details can be handled safely.
func (s *GatewayService) GetByToken(connectionToken string) (*GatewayConnection, error) {
	if s.apiToken == "" {
		return nil, errors.New("telematics: API token is required")
	}
	if connectionToken == "" || connectionToken == "." || connectionToken == ".." {
		return nil, errors.New("telematics: a connection token path segment is required")
	}
	request, err := http.NewRequest(http.MethodGet, s.baseURL+"/api/connections/"+url.PathEscape(connectionToken), nil)
	if err != nil {
		return nil, &connectionRequestError{cause: err}
	}
	request.URL.RawQuery = url.Values{"api_token": {s.apiToken}}.Encode()
	request.Header.Set("Accept", "application/json")
	var result *GatewayConnection
	if err := doConnectionRequest(s.Client, request, &result); err != nil {
		var statusError *HTTPError
		if errors.As(err, &statusError) {
			return nil, statusError
		}
		return nil, &connectionRequestError{cause: err}
	}
	return result, nil
}
