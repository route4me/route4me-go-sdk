package telematics

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
)

// RegisterVirtualVendorAccount sends the gateway's explicit registration
// request for a member, with is_virtual=true. It uses the supplied account API
// key and returns the issued token in the registration result. It does not
// store that token, change this service's credentials or follow redirects.
func (s *GatewayService) RegisterVirtualVendorAccount(apiKey string, memberID int64) (*MemberRegistration, error) {
	if apiKey == "" || memberID <= 0 {
		return nil, errors.New("telematics: an account API key and positive member ID are required")
	}
	request, err := http.NewRequest(http.MethodGet, s.baseURL+"/api", nil)
	if err != nil {
		return nil, &connectionRequestError{cause: err}
	}
	request.URL.RawQuery = url.Values{
		"api_key": {apiKey}, "member_id": {strconv.FormatInt(memberID, 10)}, "is_virtual": {"true"},
	}.Encode()
	request.Header.Set("Accept", "text/html")
	response, err := s.gatewayResponse(request)
	if err != nil {
		return nil, err
	}
	var registration *MemberRegistration
	if err := json.Unmarshal(response.Body, &registration); err != nil {
		return nil, &connectionRequestError{cause: err}
	}
	if registration == nil || registration.APIToken == "" {
		return nil, errors.New("telematics: registration response must contain an API token")
	}
	return registration, nil
}
