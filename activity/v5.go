package activity

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/route4me/route4me-go-sdk"
)

// V5BaseURL is the host for API v5 account activity requests.
const V5BaseURL = "https://wh.route4me.com/modules"

// V5Service reads account activities from the API v5 host.
type V5Service struct {
	Client *route4me.Client
}

// NewV5Service creates an activity service with the API v5 host and default timeout.
func NewV5Service(apiKey string) *V5Service {
	return NewV5ServiceWithOptions(apiKey, route4me.DefaultTimeout, V5BaseURL)
}

// NewV5ServiceWithOptions creates a service with a custom timeout and base URL.
func NewV5ServiceWithOptions(apiKey string, timeout time.Duration, baseURL string) *V5Service {
	return &V5Service{Client: route4me.NewClientWithOptions(apiKey, timeout, baseURL)}
}

// V5ActivityQuery selects a page. Nil fields use API defaults; non-nil pointers
// send the supplied value, including zero.
type V5ActivityQuery struct {
	Offset *uint `http:"offset"`
	Limit  *uint `http:"limit"`
}

// V5ActivityMember identifies the member associated with an activity.
type V5ActivityMember struct {
	ID        json.Number `json:"member_id"`
	FirstName string      `json:"member_first_name"`
	LastName  string      `json:"member_last_name"`
	Email     string      `json:"member_email"`
}

// V5Activity is an account activity. Numeric identifiers and timestamps retain
// their exact text. Route and destination IDs are separate fields.
type V5Activity struct {
	ID                 string            `json:"activity_id"`
	MemberID           json.Number       `json:"member_id"`
	Timestamp          json.Number       `json:"activity_timestamp"`
	Type               ActivityType      `json:"activity_type"`
	Message            string            `json:"activity_message"`
	RouteID            string            `json:"route_id"`
	RouteDestinationID *json.Number      `json:"route_destination_id"`
	NoteID             *string           `json:"note_id"`
	Member             *V5ActivityMember `json:"member"`
}

// V5ActivityPage retains the requested results and the total available count.
type V5ActivityPage struct {
	Results []V5Activity `json:"results"`
	Total   int64        `json:"total"`
}

// GetActivities retrieves one page from the v5 account activity feed. A nil
// query leaves pagination to the API; this method does not fetch more pages.
func (s *V5Service) GetActivities(query *V5ActivityQuery) (*V5ActivityPage, error) {
	var input interface{}
	if query != nil {
		input = query
	}
	var page *V5ActivityPage
	if err := s.Client.Do(http.MethodGet, "/api/v5.0/activity/feed", input, &page); err != nil {
		return nil, err
	}
	return page, nil
}
