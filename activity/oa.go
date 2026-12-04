package activity

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/route4me/route4me-go-sdk"
)

// OABaseURL is the separate OA activity-feed host.
const OABaseURL = "https://oa.route4me.com"

// OAService accesses the OA activity feed without changing the legacy/v4 or
// account-v5 services. Only API-key query authentication is selected here;
// requests require a non-empty key and do not select alternate schema auth modes.
type OAService struct {
	Client *route4me.Client
}

// NewOAService selects https://oa.route4me.com and the SDK's default timeout.
func NewOAService(apiKey string) *OAService {
	return NewOAServiceWithOptions(apiKey, route4me.DefaultTimeout, OABaseURL)
}

// NewOAServiceWithOptions selects a custom OA host and timeout without requests.
func NewOAServiceWithOptions(apiKey string, timeout time.Duration, baseURL string) *OAService {
	return &OAService{Client: route4me.NewClientWithOptions(apiKey, timeout, baseURL)}
}

// OAFeedQuery filters one feed response. Nil fields are omitted; pointers
// preserve explicit zero, empty and false values. Hidden is the list filter,
// distinct from the event's hide flag. No timestamps or cursors are advanced.
type OAFeedQuery struct {
	FromTS *int64
	TrimTS *int64
	Offset *int64
	Limit  *int64
	Type   *string
	Hidden *bool
}

// GetFeed performs one GET /api/v1/feed/all. "all" is the resource name, not a
// promise to fetch every page. The published response has a data array and
// metadata; both remain intact in the raw body, including unknown fields.
func (s *OAService) GetFeed(query *OAFeedQuery) (*RawResponse, error) {
	values := make(url.Values)
	if query != nil {
		setInteger := func(key string, value *int64) {
			if value != nil {
				values.Set(key, strconv.FormatInt(*value, 10))
			}
		}
		setInteger("from_ts", query.FromTS)
		setInteger("trim_ts", query.TrimTS)
		setInteger("offset", query.Offset)
		setInteger("limit", query.Limit)
		if query.Type != nil {
			values.Set("type", *query.Type)
		}
		if query.Hidden != nil {
			values.Set("hidden", strconv.FormatBool(*query.Hidden))
		}
	}
	return sendOperation(s.Client, http.MethodGet, "/api/v1/feed/all", values, nil)
}

// GetEvent reads one OA event. Its data object and metadata remain undecoded.
func (s *OAService) GetEvent(eventID string) (*RawResponse, error) {
	return s.event(eventID, nil)
}

// SetEventHidden forwards the OA event's boolean hide flag. The published cURL
// request and Feed_activity_patch schema both use GET, despite the schema name.
// This is a visibility operation, not a request to include hidden list results.
// It performs no read-back or explicit retry; redirects are refused. Any retry
// policy inside the caller's transport remains the caller's responsibility.
func (s *OAService) SetEventHidden(eventID string, hidden bool) (*RawResponse, error) {
	return s.event(eventID, url.Values{"hide": {strconv.FormatBool(hidden)}})
}

func (s *OAService) event(eventID string, query url.Values) (*RawResponse, error) {
	if eventID == "" || eventID == "." || eventID == ".." {
		return nil, errors.New("activity: OA event ID without dot segments is required")
	}
	return sendOperation(s.Client, http.MethodGet, "/api/v1/feed/event/"+url.PathEscape(eventID), query, nil)
}
