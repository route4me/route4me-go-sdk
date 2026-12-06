package users

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
)

// UpdateMemberCustomData sends a string dictionary to the v4 user endpoint and
// returns the custom_data from its response. Configure the client with the API
// host or a custom endpoint. The member ID is a query parameter. An empty map
// sends an empty object. The method performs a single write without fetching
// or merging previous values and does not follow redirects.
func (s *Service) UpdateMemberCustomData(id int64, fields map[string]string) (map[string]string, error) {
	if id <= 0 || fields == nil {
		return nil, errors.New("users: member ID and custom data are required")
	}
	body, err := json.Marshal(struct {
		CustomData map[string]string `json:"custom_data"`
	}{CustomData: fields})
	if err != nil {
		return nil, err
	}
	request, err := http.NewRequest(http.MethodPut, s.Client.BaseURL+endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, &legacyMemberTransportError{cause: err}
	}
	request.GetBody = nil
	request.Header.Set("Content-Type", "application/json")
	request.URL.RawQuery = url.Values{"api_key": {s.Client.APIKey}, "member_id": {strconv.FormatInt(id, 10)}}.Encode()
	raw, err := s.doMemberRequest(request)
	if err != nil {
		return nil, err
	}
	var member *struct {
		CustomData map[string]string `json:"custom_data"`
	}
	if err := json.Unmarshal(raw, &member); err != nil {
		return nil, err
	}
	if member == nil {
		return nil, errors.New("users: expected a member object")
	}
	return member.CustomData, nil
}
