package users

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
)

type teamUserDeleteResponse []TeamUser

func (result *teamUserDeleteResponse) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	// The public example returns an object; the schema permits an array with
	// no minimum or maximum length. Preserve every returned record.
	if len(data) > 0 && data[0] == '{' {
		var member TeamUser
		if err := json.Unmarshal(data, &member); err != nil {
			return err
		}
		*result = []TeamUser{member}
		return nil
	}
	var members []TeamUser
	if err := json.Unmarshal(data, &members); err != nil {
		return err
	}
	*result = members
	return nil
}

// DeleteTeamUser removes one sub-user by member ID, without a request body.
// It returns the API's team-user array, or a one-entry slice for the documented
// object response. An empty array remains non-nil; null returns a nil slice.
// Success does not require the API to echo the removed user.
func (s *V5Service) DeleteTeamUser(id int64) ([]TeamUser, error) {
	if id <= 0 {
		return nil, errors.New("users: a positive member ID is required")
	}
	var result teamUserDeleteResponse
	if err := s.Client.Do(http.MethodDelete, teamUsersEndpoint+"/"+strconv.FormatInt(id, 10), nil, &result); err != nil {
		return nil, err
	}
	return []TeamUser(result), nil
}
