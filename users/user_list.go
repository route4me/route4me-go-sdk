package users

import "net/http"

const userListEndpoint = "/api/member/view_users.php"

// UserListQuery controls pagination for the legacy member-user list endpoint.
// Non-nil pointers preserve explicit zero values; nil fields are omitted.
type UserListQuery struct {
	Limit  *int `http:"limit"`
	Offset *int `http:"offset"`
}

// UserSummary is a member returned by the legacy member-user list endpoint.
// Its string IDs and lowercase field names differ from the v4 Member resource.
type UserSummary struct {
	ID                     string     `json:"member_id"`
	FirstName              string     `json:"member_first_name"`
	LastName               string     `json:"member_last_name"`
	Email                  string     `json:"member_email"`
	AccountTypeID          string     `json:"account_type_id"`
	Type                   MemberType `json:"member_type"`
	PhoneNumber            string     `json:"phone_number"`
	ReadOnlyUser           string     `json:"readonly_user"`
	ShowSuperuserAddresses bool       `json:"show_superuser_addresses"`
	APIKey                 string     `json:"api_key"`
	HashedMemberID         string     `json:"hashed_member_id"`
}

// GetUsers retrieves the bare user array from /api/member/view_users.php.
// GetSubusers uses the separate v4 endpoint and its results envelope.
func (s *Service) GetUsers(query *UserListQuery) ([]UserSummary, error) {
	if query == nil {
		query = &UserListQuery{}
	}
	var response []UserSummary
	err := s.Client.Do(http.MethodGet, userListEndpoint, query, &response)
	return response, err
}
