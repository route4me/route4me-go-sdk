package orders

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/route4me/route4me-go-sdk"
)

// V5BaseURL is the published API v5 orders host.
const V5BaseURL = "https://wh.route4me.com/modules"

// V5Service provides v5 order operations separately from the v4 Service.
type V5Service struct {
	Client *route4me.Client
}

// NewV5Service uses the published v5 host and default timeout.
func NewV5Service(apiKey string) *V5Service {
	return NewV5ServiceWithOptions(apiKey, route4me.DefaultTimeout, V5BaseURL)
}

// NewV5ServiceWithOptions uses the supplied timeout and base URL.
func NewV5ServiceWithOptions(apiKey string, timeout time.Duration, baseURL string) *V5Service {
	return &V5Service{Client: route4me.NewClientWithOptions(apiKey, timeout, baseURL)}
}

// HistoryQuery optionally selects an order by ID or tracking number. Nil fields
// are omitted; non-nil pointers retain explicit zero and empty values.
type HistoryQuery struct {
	OrderID        *int64  `http:"order_id"`
	TrackingNumber *string `http:"tracking_number"`
}

// HistoryEntry is one order-history event. Numeric fields retain exact text,
// including quoted numbers. OrderDiffs and OrderModel preserve the original JSON:
// the reference SDK defines both structured and JSON-encoded string variants.
type HistoryEntry struct {
	CreatedTimestamp json.Number     `json:"created_timestamp"`
	OrderID          json.Number     `json:"order_id"`
	EventType        json.Number     `json:"event_type"`
	MemberID         json.Number     `json:"member_id"`
	RootMemberID     json.Number     `json:"root_member_id"`
	OrderDiffs       json.RawMessage `json:"order_diffs"`
	OrderModel       json.RawMessage `json:"order_model"`
}

// HistoryPage retains the response records in their received order and the
// opaque next-page cursor. A nil cursor means absent/null; an empty string stays
// distinct. Results preserves the distinction between empty and null arrays.
type HistoryPage struct {
	NextPageCursor *string        `json:"next_page_cursor"`
	Results        []HistoryEntry `json:"results"`
}

// GetHistory retrieves one history response. It does not follow the returned
// cursor: the reference request contracts specify only order_id and
// tracking_number, without a continuation-query parameter.
func (s *V5Service) GetHistory(query *HistoryQuery) (*HistoryPage, error) {
	var input interface{}
	if query != nil {
		input = query
	}
	response := &HistoryPage{}
	if err := s.Client.Do(http.MethodGet, "/api/v5.0/orders/history", input, response); err != nil {
		return nil, err
	}
	return response, nil
}
