package activity

import (
	"encoding/json"
	"net/http"
)

// FeedQuery optionally filters the v4 activity feed. Empty route/type values
// omit those filters. Nil pagination fields omit them; pointers preserve zero.
type FeedQuery struct {
	RouteID string       `http:"route_id"`
	Type    ActivityType `http:"activity_type"`
	Limit   *uint        `http:"limit"`
	Offset  *uint        `http:"offset"`
}

// FeedActivity describes a v4 feed event separately from the legacy Activity
// model. Numeric IDs and timestamps retain their exact text, accepting quoted
// and numeric representations. NoteID and Member retain their original JSON.
type FeedActivity struct {
	ID                 string          `json:"activity_id"`
	Type               ActivityType    `json:"activity_type"`
	Timestamp          json.Number     `json:"activity_timestamp"`
	Message            string          `json:"activity_message"`
	RouteID            string          `json:"route_id"`
	RouteName          string          `json:"route_name"`
	RouteDestinationID json.Number     `json:"route_destination_id"`
	MemberID           json.Number     `json:"member_id"`
	NoteID             json.RawMessage `json:"note_id"`
	NoteType           *string         `json:"note_type"`
	NoteContents       *string         `json:"note_contents"`
	NoteFile           *string         `json:"note_file"`
	DestinationName    *string         `json:"destination_name"`
	DestinationAlias   *string         `json:"destination_alias"`
	Member             json.RawMessage `json:"member"`
}

// FeedPage preserves one v4 activity-feed response and its pagination metadata.
// GetFeed does not automatically follow NextPageCursor or request another page.
type FeedPage struct {
	Results        []FeedActivity `json:"results"`
	Total          json.Number    `json:"total"`
	NextPageCursor string         `json:"next_page_cursor"`
}

// GetFeed reads /api.v4/activity_feed.php. A nil query requests the API defaults.
// RouteID and Type can be combined to read one route's activities of a type.
// It uses the configured Client; the public v4 base URL is https://api.route4me.com.
// This is separate from Get, which retains its legacy endpoint and models.
func (s *Service) GetFeed(query *FeedQuery) (*FeedPage, error) {
	var input interface{}
	if query != nil {
		input = query
	}
	var page FeedPage
	if err := s.Client.Do(http.MethodGet, "/api.v4/activity_feed.php", input, &page); err != nil {
		return nil, err
	}
	return &page, nil
}
