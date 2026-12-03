package users

import (
	"errors"
	"net/http"
)

// TeamUserBulkOptions selects how the API handles conflicting team users.
// Conflicts accepts fail, overwrite or skip. Empty uses the API default, fail.
type TeamUserBulkOptions struct {
	Conflicts string
}

// BulkCreateTeamUsers submits multiple writable team-user records in one request.
// The returned array may be empty; it is not assumed to have one entry for each
// submitted user. Returned order is preserved, and inputs are not mutated.
func (s *V5Service) BulkCreateTeamUsers(members []TeamUserParams, options *TeamUserBulkOptions) ([]TeamUser, error) {
	if len(members) == 0 {
		return nil, errors.New("users: at least one team user is required")
	}
	request := &struct {
		Users     []TeamUserParams `json:"users"`
		Conflicts string           `http:"conflicts" json:"-"`
	}{Users: members}
	if options != nil {
		request.Conflicts = options.Conflicts
	}
	var result []TeamUser
	if err := s.Client.Do(http.MethodPost, "/api/v5.0/team/bulk-insert", request, &result); err != nil {
		return nil, err
	}
	return result, nil
}
