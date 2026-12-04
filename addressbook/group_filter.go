package addressbook

import (
	"encoding/json"
	"errors"
	"net/http"
)

// GroupContactSearch selects one page of legacy contacts using a JSON filter.
// Filter accepts query and display as well as other server-supported fields.
// A non-nil Fields, Offset or Limit sends the supplied value, including an
// empty projection or zero. AppVersion is an optional query parameter.
type GroupContactSearch struct {
	Fields     *[]string                  `json:"fields,omitempty"`
	Offset     *uint                      `json:"offset,omitempty"`
	Limit      *uint                      `json:"limit,omitempty"`
	Filter     map[string]json.RawMessage `json:"filter"`
	AppVersion string                     `http:"app_version" json:"-"`
}

// GetContactsByGroupFilter searches contacts with filter conditions using the
// legacy address book POST endpoint. It returns the server's rows, fields and
// total for one page without creating a contact or a saved group.
func (s *Service) GetContactsByGroupFilter(query *GroupContactSearch) (*SearchPage, error) {
	if query == nil || len(query.Filter) == 0 {
		return nil, errors.New("addressbook: contact search filter fields are required")
	}
	var page *SearchPage
	if err := s.Client.Do(http.MethodPost, endpoint, query, &page); err != nil {
		return nil, err
	}
	if page == nil {
		return nil, errors.New("addressbook: expected a group contact search response object")
	}
	return page, nil
}
