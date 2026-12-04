package users

import (
	"errors"
	"net/http"
	"net/url"
)

// GetAdmin reads one OA administrator account.
func (s *OAService) GetAdmin(id string) (*OAResponse, error) {
	return s.getOAAccount("admins", id)
}

// GetAffiliate reads one OA affiliate account.
func (s *OAService) GetAffiliate(id string) (*OAResponse, error) {
	return s.getOAAccount("affiliates", id)
}

// GetParticipant reads one OA participant account.
func (s *OAService) GetParticipant(id string) (*OAResponse, error) {
	return s.getOAAccount("participants", id)
}

// GetVendor reads one OA telematics vendor account.
func (s *OAService) GetVendor(id string) (*OAResponse, error) {
	return s.getOAAccount("vendors", id)
}

func (s *OAService) getOAAccount(resource, id string) (*OAResponse, error) {
	if !validOAPathID(id) {
		return nil, errors.New("users: an OA account ID is required")
	}
	return s.oaAccountRequest(http.MethodGet, "/api/v1/user/"+resource+"/"+url.PathEscape(id), nil)
}

// GetParticipantConnection reads one connection belonging to an OA participant.
func (s *OAService) GetParticipantConnection(participantID, connectionID string) (*OAResponse, error) {
	return s.participantConnectionRequest(http.MethodGet, participantID, connectionID)
}

// DeleteParticipantConnection deletes the specified OA connection and returns
// its acknowledgment. The method makes no subsequent lookup or login request.
func (s *OAService) DeleteParticipantConnection(participantID, connectionID string) (*OAResponse, error) {
	return s.participantConnectionRequest(http.MethodDelete, participantID, connectionID)
}

func (s *OAService) participantConnectionRequest(method, participantID, connectionID string) (*OAResponse, error) {
	path, err := participantConnectionPath(participantID, connectionID)
	if err != nil {
		return nil, err
	}
	return s.oaAccountRequest(method, path, nil)
}

func (s *OAService) oaAccountRequest(method, path string, query url.Values) (*OAResponse, error) {
	if s.Client.APIKey == "" {
		return nil, errors.New("users: OA API key is required")
	}
	request, err := http.NewRequest(method, s.Client.BaseURL+path, nil)
	if err != nil {
		return nil, &oaRequestError{cause: err}
	}
	if len(query) == 0 {
		request.URL.RawQuery = "api_key=" + url.QueryEscape(s.Client.APIKey)
	} else {
		query.Set("api_key", s.Client.APIKey)
		request.URL.RawQuery = query.Encode()
	}
	if method == http.MethodDelete {
		request.Header.Set("Content-Type", "application/json")
	}
	return s.sendOA(request)
}
