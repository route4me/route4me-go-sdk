package addressbook

import (
	"encoding/json"
	"errors"
	"net/http"
)

// SearchQuery selects one page of legacy v4 address book contacts. AddressID
// and Fields are comma-separated. Nil numeric filters are omitted and non-nil
// filters send the supplied value, including zero.
type SearchQuery struct {
	AddressID string `http:"address_id"`
	Query     string `http:"query"`
	Fields    string `http:"fields"`
	Display   string `http:"display"`
	Limit     *int   `http:"limit"`
	Offset    *int   `http:"offset"`
	Start     *int   `http:"start"`
	End       *int   `http:"end"`
}

// SearchPage contains the contacts or projected rows from a v4 search.
// Results preserves each row as JSON. Decode object rows into Contact, or use
// Fields for the column order when decoding rows of selected values.
type SearchPage struct {
	Results    []json.RawMessage `json:"results"`
	Total      int64             `json:"total"`
	Fields     []string          `json:"fields"`
	IndexQuery string            `json:"index_query"`
}

// Search returns one page of contacts or selected fields. A nil query omits
// all optional filters. The caller controls which page to request next.
func (s *Service) Search(query *SearchQuery) (*SearchPage, error) {
	var page *SearchPage
	if err := s.Client.Do(http.MethodGet, endpoint, query, &page); err != nil {
		return nil, err
	}
	if page == nil {
		return nil, errors.New("addressbook: expected a search response object")
	}
	return page, nil
}
