package addressbook

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/route4me/route4me-go-sdk/utils"
)

const groupEndpoint = "/api.v4/address_book_group.php"

// Group is a legacy v4 address book group and its contact selection rules.
// MemberID accepts the numeric and quoted numeric forms returned by the API.
type Group struct {
	ID       string       `json:"group_id,omitempty"`
	Name     string       `json:"group_name,omitempty"`
	Color    string       `json:"group_color,omitempty"`
	Icon     string       `json:"group_icon,omitempty"`
	MemberID json.Number  `json:"member_id,omitempty"`
	Filter   *GroupFilter `json:"filter,omitempty"`
	Valid    *bool        `json:"valid,omitempty"`
}

// GroupFilter combines contact selection rules using an AND or OR condition.
type GroupFilter struct {
	Condition string      `json:"condition,omitempty"`
	Rules     []GroupRule `json:"rules,omitempty"`
}

// GroupRule compares a contact field with a JSON value using an API operator.
// Value can contain a scalar or an array, depending on the operator.
type GroupRule struct {
	ID       string      `json:"id,omitempty"`
	Field    string      `json:"field,omitempty"`
	Type     string      `json:"type,omitempty"`
	Input    string      `json:"input,omitempty"`
	Operator string      `json:"operator,omitempty"`
	Value    interface{} `json:"value,omitempty"`
}

// GroupQuery selects a page of legacy v4 address book groups.
// Zero values leave the API's pagination defaults unchanged.
type GroupQuery struct {
	Limit  uint `http:"limit"`
	Offset uint `http:"offset"`
}

// GetGroups retrieves legacy v4 address book groups. A nil query lists groups
// without optional pagination parameters.
func (s *Service) GetGroups(query *GroupQuery) ([]Group, error) {
	if query == nil {
		query = &GroupQuery{}
	}
	var groups []Group
	err := s.Client.Do(http.MethodGet, groupEndpoint, query, &groups)
	return groups, err
}

// GetGroup retrieves one legacy v4 address book group by its ID.
func (s *Service) GetGroup(id string) (*Group, error) {
	if id == "" {
		return nil, errors.New("group ID is required")
	}
	query := &struct {
		ID string `http:"group_id"`
	}{ID: id}
	group := &Group{}
	err := s.Client.Do(http.MethodGet, groupEndpoint, query, group)
	return group, err
}

// AddGroup creates a legacy v4 address book group from a JSON payload.
func (s *Service) AddGroup(group *Group) (*Group, error) {
	if group == nil {
		return nil, errors.New("group is required")
	}
	created := &Group{}
	err := s.Client.Do(http.MethodPost, groupEndpoint, group, created)
	return created, err
}

// UpdateGroup updates a legacy v4 address book group. The payload must include
// its ID; omitted fields are not sent.
func (s *Service) UpdateGroup(group *Group) (*Group, error) {
	if group == nil || group.ID == "" {
		return nil, errors.New("group ID is required")
	}
	updated := &Group{}
	err := s.Client.Do(http.MethodPut, groupEndpoint, group, updated)
	return updated, err
}

// DeleteGroup removes a legacy v4 address book group by sending its ID in JSON.
// It returns the status reported by the API.
func (s *Service) DeleteGroup(id string) (bool, error) {
	if id == "" {
		return false, errors.New("group ID is required")
	}
	request := &struct {
		ID string `json:"group_id"`
	}{ID: id}
	response := &utils.StatusResponse{}
	err := s.Client.Do(http.MethodDelete, groupEndpoint, request, response)
	return response.Status, err
}
