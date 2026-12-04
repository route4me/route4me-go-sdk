package addressbook

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
)

const v5GroupsEndpoint = "/api/v5.0/address-book/groups"

// V5Group describes a v5 address-book group. Filter preserves the complete
// recursive rule object, including nested groups and exact numeric values.
// Legacy Service group methods and the Group model remain independent.
type V5Group struct {
	ID       string          `json:"group_id"`
	Name     string          `json:"group_name"`
	Color    string          `json:"group_color"`
	Icon     string          `json:"group_icon"`
	MemberID json.Number     `json:"member_id"`
	Filter   json.RawMessage `json:"filter"`
}

// V5GroupFilterRequest selects contacts using a required JSON rules object.
// Rules can contain nested AND/OR groups. Fields and OrderBy are optional;
// a pointer to an empty slice sends an empty array. Each OrderBy pair contains
// a field and direction. Display is an optional query parameter: all (the
// server default), routed or unrouted. It is not included in the JSON body.
type V5GroupFilterRequest struct {
	Rules       json.RawMessage `json:"rules"`
	BoundingBox *BoundingBox    `json:"bounding_box,omitempty"`
	Fields      *[]string       `json:"fields,omitempty"`
	OrderBy     *[][2]string    `json:"order_by,omitempty"`
	Display     *string         `http:"display" json:"-"`
}

// GetGroups lists v5 address-book groups from the results envelope, retaining
// response order and distinguishing an empty results array from null/missing.
func (s *V5Service) GetGroups() ([]V5Group, error) {
	body, err := s.contactRequest(http.MethodGet, v5GroupsEndpoint, nil)
	if err != nil {
		return nil, err
	}
	var response *struct {
		Results []V5Group `json:"results"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, err
	}
	if response == nil {
		return nil, errors.New("addressbook: expected a group results object")
	}
	return response.Results, nil
}

// FilterByGroupRules returns contacts matching group rules, not group records.
// It posts to /groups/filter/all and preserves the returned contact JSON,
// fields and total. It makes one request without inferring pagination.
// Rules must be a JSON object; the server validates the rule vocabulary.
func (s *V5Service) FilterByGroupRules(request *V5GroupFilterRequest) (*V5ContactsResult, error) {
	if request == nil {
		return nil, errors.New("addressbook: group rules are required")
	}
	rules := bytes.TrimSpace(request.Rules)
	if len(rules) == 0 || rules[0] != '{' || !json.Valid(rules) {
		return nil, errors.New("addressbook: group rules must be a JSON object")
	}
	body, err := s.contactRequest(http.MethodPost, v5GroupsEndpoint+"/filter/all", request)
	if err != nil {
		return nil, err
	}
	var result *V5ContactsResult
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, err
	}
	if result == nil {
		return nil, errors.New("addressbook: expected a contact results object")
	}
	return result, nil
}
