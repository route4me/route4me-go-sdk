package orders

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/route4me/route4me-go-sdk"
)

// BaseURL is the published v4 orders API host.
const BaseURL = "https://api.route4me.com"

// NewService creates an orders service using the published API host.
func NewService(apiKey string) *Service {
	return NewServiceWithOptions(apiKey, route4me.DefaultTimeout, BaseURL)
}

// NewServiceWithOptions uses the supplied timeout and base URL.
func NewServiceWithOptions(apiKey string, timeout time.Duration, baseURL string) *Service {
	return &Service{Client: route4me.NewClientWithOptions(apiKey, timeout, baseURL)}
}

// UpdatesQuery selects changes using the last known Unix timestamp in seconds.
// Nil omits the parameter; a non-nil pointer includes explicit zero values.
type UpdatesQuery struct {
	LastKnownTimestamp *int64 `http:"last_known_ts"`
}

// OrderUpdate contains one reported change. OrderID retains exact numeric text,
// including quoted numbers. UpdatedTimestamp retains the original JSON Unix
// timestamp representation, and CustomData retains the original custom-data JSON
// without converting numbers to float64. An omitted raw field remains nil.
type OrderUpdate struct {
	OrderID          json.Number     `json:"order_id"`
	UpdatedTimestamp json.RawMessage `json:"updated_timestamp"`
	CustomData       json.RawMessage `json:"EXT_FIELD_custom_data"`
}

// GetUpdates retrieves one changes response without polling or advancing a
// cursor. The API references do not specify ordering or timestamp boundary
// inclusivity. The caller controls subsequent LastKnownTimestamp values.
func (s *Service) GetUpdates(query *UpdatesQuery) ([]OrderUpdate, error) {
	var input interface{}
	if query != nil {
		input = query
	}
	var response struct {
		Data []OrderUpdate `json:"data"`
	}
	if err := s.Client.Do(http.MethodGet, "/api.v4/orders/changes.php", input, &response); err != nil {
		return nil, err
	}
	return response.Data, nil
}
