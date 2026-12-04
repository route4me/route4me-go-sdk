package addressbook

import (
	"errors"
	"net/http"
)

const groupSearchEndpoint = "/api/address_book/get_search_group_addresses.php"

// GetContactsByGroup reads contacts selected by an existing legacy address-book
// group. The group ID and optional field names are sent in a JSON body. A nil
// fields slice omits the projection; an empty non-nil slice sends an empty array.
// Field order and duplicates are preserved, and input slices are not modified.
//
// Results may contain contact objects or arrays of projected values. Decode
// object rows into Contact. For projected rows, use the requested field order
// when the response does not include Fields. Total and IndexQuery are retained.
// This method makes one request and does not create or change groups, fetch
// further pages, or perform the separate POST /api.v4/address_book.php filter
// search. It uses the client's configured base URL and HTTP client.
func (s *Service) GetContactsByGroup(groupID string, fields []string) (*SearchPage, error) {
	if groupID == "" {
		return nil, errors.New("addressbook: a group ID is required")
	}
	request := &struct {
		Fields  *[]string `json:"fields,omitempty"`
		GroupID string    `json:"group_id"`
	}{GroupID: groupID}
	if fields != nil {
		request.Fields = &fields
	}
	var page *SearchPage
	if err := s.Client.Do(http.MethodPost, groupSearchEndpoint, request, &page); err != nil {
		return nil, err
	}
	if page == nil {
		return nil, errors.New("addressbook: expected a group contact search response object")
	}
	return page, nil
}
