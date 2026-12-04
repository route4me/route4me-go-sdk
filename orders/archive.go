package orders

import (
	"encoding/json"
	"errors"
	"net/http"
)

// ArchiveFilters optionally selects archived orders by the documented day_added
// strings. A nil DayAdded omits the property; a pointer to an empty slice sends [].
type ArchiveFilters struct {
	DayAdded *[]string `json:"day_added,omitempty"`
}

// ArchiveQuery supplies the cursor, page size and filters for archived-order
// listing. Nil fields are omitted; non-nil pointers retain empty/zero values.
// The SDK does not invent a page-size default or interpret the cursor.
type ArchiveQuery struct {
	Cursor  *string         `json:"cursor,omitempty"`
	PerPage *int64          `json:"per_page,omitempty"`
	Filters *ArchiveFilters `json:"filters,omitempty"`
}

// ArchivePage preserves one archived-order response without converting order
// fields to floating-point values. Missing/null cursor is nil; empty is distinct.
type ArchivePage struct {
	NextPageCursor *string           `json:"next_page_cursor"`
	Items          []json.RawMessage `json:"items"`
}

// GetArchivedOrders reads one page using POST /api/v5.0/orders/archive. It does
// not move orders into an archive. A nil query sends {}, and returned cursors
// are retained without making subsequent requests.
func (s *V5Service) GetArchivedOrders(query *ArchiveQuery) (*ArchivePage, error) {
	if query == nil {
		query = &ArchiveQuery{}
	}
	var response *ArchivePage
	if err := s.Client.Do(http.MethodPost, "/api/v5.0/orders/archive", query, &response); err != nil {
		return nil, err
	}
	if response == nil {
		return nil, errors.New("orders: expected an archived-order response object")
	}
	return response, nil
}
