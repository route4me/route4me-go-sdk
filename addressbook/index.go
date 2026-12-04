package addressbook

import (
	"encoding/json"
	"errors"
	"net/http"
)

// V5ListQuery selects contacts using limit and offset. Fields is a
// comma-separated list. Nil parameters are omitted.
type V5ListQuery struct {
	Fields  *string `http:"fields"`
	Display *string `http:"display"`
	Query   *string `http:"query"`
	Limit   *int    `http:"limit"`
	Offset  *int    `http:"offset"`
}

// V5PageQuery selects one numbered page. Fields is a comma-separated list.
// Non-nil parameters are sent as supplied, including zero or an empty query.
type V5PageQuery struct {
	Fields  *string `http:"fields"`
	Display *string `http:"display"`
	Query   *string `http:"query"`
	Page    *int    `http:"page"`
	PerPage *int    `http:"per_page"`
}

// V5ContactSelection specifies fields, structured filters and sort order in a
// POST request. Filter is the API's JSON filter object, which can include
// selected areas, bounds and assignment criteria. Each OrderBy entry contains
// a field and direction. A pointer to an empty slice sends an empty array.
type V5ContactSelection struct {
	Fields  *[]string       `json:"fields,omitempty"`
	Filter  json.RawMessage `json:"filter,omitempty"`
	OrderBy *[][2]string    `json:"order_by,omitempty"`
}

// V5ListRequest selects contacts with JSON filters and optional limit/offset.
type V5ListRequest struct {
	V5ContactSelection
	Limit  *int `json:"limit,omitempty"`
	Offset *int `json:"offset,omitempty"`
}

// V5PageRequest selects a numbered page with JSON filters.
type V5PageRequest struct {
	V5ContactSelection
	Page    *int `json:"page,omitempty"`
	PerPage *int `json:"per_page,omitempty"`
}

// V5ContactPage preserves the returned contact fields, order and total.
// The numbered-page endpoint also supplies current_page, last_page and per_page.
type V5ContactPage struct {
	V5ContactsResult
	CurrentPage *json.Number `json:"current_page"`
	LastPage    *json.Number `json:"last_page"`
	PerPage     *json.Number `json:"per_page"`
}

func (s *V5Service) contactIndex(method, path string, input interface{}) (*V5ContactPage, error) {
	body, err := s.contactRequest(method, v5AddressesEndpoint+"/index/"+path, input)
	if err != nil {
		return nil, err
	}
	var page *V5ContactPage
	if err := json.Unmarshal(body, &page); err != nil {
		return nil, err
	}
	if page == nil {
		return nil, errors.New("addressbook: expected a contact index response object")
	}
	return page, nil
}

// List returns one v5 contact list response with optional limit and offset.
func (s *V5Service) List(query *V5ListQuery) (*V5ContactPage, error) {
	return s.contactIndex(http.MethodGet, "all", query)
}

// ListByFilter posts structured filters to the v5 contact index. A nil
// request sends an empty JSON object.
func (s *V5Service) ListByFilter(request *V5ListRequest) (*V5ContactPage, error) {
	if request == nil {
		request = &V5ListRequest{}
	}
	return s.contactIndex(http.MethodPost, "all", request)
}

// ListPage retrieves a single numbered page and its pagination metadata.
func (s *V5Service) ListPage(query *V5PageQuery) (*V5ContactPage, error) {
	return s.contactIndex(http.MethodGet, "pagination", query)
}

// ListPageByFilter posts structured filters and retrieves one numbered page.
// A nil request sends an empty JSON object.
func (s *V5Service) ListPageByFilter(request *V5PageRequest) (*V5ContactPage, error) {
	if request == nil {
		request = &V5PageRequest{}
	}
	return s.contactIndex(http.MethodPost, "pagination", request)
}
