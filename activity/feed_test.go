package activity_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/activity"
)

type feedFixture struct {
	path, response string
	query          url.Values
	status         int
	err            error
	body           io.ReadCloser
	calls          int
}

// This strict in-memory transport never delegates to a network transport.
func (fixture *feedFixture) RoundTrip(request *http.Request) (*http.Response, error) {
	fixture.calls++
	if request.Body != nil {
		defer request.Body.Close()
		body, err := io.ReadAll(request.Body)
		if err != nil || len(body) != 0 {
			return nil, errors.New("unexpected activity feed request body")
		}
	}
	wantQuery := url.Values{"api_key": {"example-key"}, "format": {"json"}}
	for key, values := range fixture.query {
		wantQuery[key] = values
	}
	if fixture.calls != 1 || request.Method != http.MethodGet || request.URL.Scheme != "https" ||
		request.URL.Host != "example.invalid" || request.URL.EscapedPath() != fixture.path ||
		request.ContentLength != 0 || request.Header.Get("Content-Type") != "" ||
		!reflect.DeepEqual(request.URL.Query(), wantQuery) {
		return nil, errors.New("unexpected activity feed request")
	}
	if fixture.err != nil {
		return nil, fixture.err
	}
	body := fixture.body
	if body == nil {
		body = io.NopCloser(strings.NewReader(fixture.response))
	}
	return &http.Response{StatusCode: fixture.status, Body: body, Request: request}, nil
}

func newFeedFixture(query url.Values, response string) (*activity.Service, *feedFixture) {
	service := &activity.Service{Client: route4me.NewClientWithOptions("example-key", 7*time.Second, "https://example.invalid")}
	fixture := &feedFixture{path: "/api.v4/activity_feed.php", query: query, response: response, status: http.StatusOK}
	service.Client.Client.Transport = fixture
	return service, fixture
}

func TestActivityFeedQuery(t *testing.T) {
	zero, limit, offset := uint(0), uint(2), uint(3)
	for _, tc := range []struct {
		name  string
		query *activity.FeedQuery
		want  url.Values
	}{
		{"nil", nil, nil},
		{"defaults", &activity.FeedQuery{}, nil},
		{"type", &activity.FeedQuery{Type: activity.InsertDestination}, url.Values{"activity_type": {"insert-destination"}}},
		{"route and type", &activity.FeedQuery{RouteID: "route +&?", Type: activity.DeleteDestination}, url.Values{"route_id": {"route +&?"}, "activity_type": {"delete-destination"}}},
		{"route", &activity.FeedQuery{RouteID: "route-1"}, url.Values{"route_id": {"route-1"}}},
		{"zero pagination", &activity.FeedQuery{Limit: &zero, Offset: &zero}, url.Values{"limit": {"0"}, "offset": {"0"}}},
		{"pagination", &activity.FeedQuery{Limit: &limit, Offset: &offset}, url.Values{"limit": {"2"}, "offset": {"3"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before, err := json.Marshal(tc.query)
			if err != nil {
				t.Fatal(err)
			}
			service, fixture := newFeedFixture(tc.want, `{"results":[],"total":0}`)
			client := service.Client.Client
			page, err := service.GetFeed(tc.query)
			if err != nil || page == nil || page.Results == nil || len(page.Results) != 0 || page.Total != "0" || fixture.calls != 1 {
				t.Fatalf("feed defaults changed: %v", err)
			}
			after, err := json.Marshal(tc.query)
			if err != nil || string(before) != string(after) || service.Client.Client != client || client.Transport != fixture || client.Timeout != 7*time.Second {
				t.Fatal("feed query or configured client changed")
			}
		})
	}
}

func TestActivityFeedResponse(t *testing.T) {
	service, fixture := newFeedFixture(nil, `{"results":[{"activity_id":"event-a","activity_type":"insert-destination","activity_timestamp":"9223372036854775807","activity_message":"Stop inserted","route_id":"route-a","route_name":"Morning","route_destination_id":"9007199254740993","member_id":9007199254740993,"note_id":"note-a","note_type":"text","note_contents":"Synthetic note","note_file":"","destination_name":"Stop","destination_alias":"A","member":{"member_id":9007199254740993}},{"activity_id":"event-b","activity_timestamp":1767225600,"route_destination_id":17,"member_id":"42","note_id":23},{"activity_timestamp":null,"route_destination_id":null,"note_id":null,"member":null}],"total":9007199254740993,"next_page_cursor":"next-synthetic"}`)
	body := &feedBody{Reader: strings.NewReader(fixture.response)}
	fixture.body = body
	page, err := service.GetFeed(nil)
	if err != nil || page == nil || len(page.Results) != 3 || page.Total != "9007199254740993" || page.NextPageCursor != "next-synthetic" || fixture.calls != 1 || !body.closed {
		t.Fatalf("feed response or metadata changed: %v", err)
	}
	first, second, third := page.Results[0], page.Results[1], page.Results[2]
	if first.ID != "event-a" || first.Type != activity.InsertDestination || first.Timestamp != "9223372036854775807" || first.Message != "Stop inserted" || first.RouteID != "route-a" || first.RouteName != "Morning" || first.RouteDestinationID != "9007199254740993" || first.MemberID != "9007199254740993" || string(first.NoteID) != `"note-a"` || string(first.Member) != `{"member_id":9007199254740993}` {
		t.Fatal("feed identity, timestamp or raw fields changed")
	}
	if first.NoteType == nil || *first.NoteType != "text" || first.NoteContents == nil || *first.NoteContents != "Synthetic note" || first.NoteFile == nil || *first.NoteFile != "" || first.DestinationName == nil || *first.DestinationName != "Stop" || first.DestinationAlias == nil || *first.DestinationAlias != "A" {
		t.Fatal("feed optional fields changed")
	}
	if second.ID != "event-b" || second.Timestamp != "1767225600" || second.RouteDestinationID != "17" || second.MemberID != "42" || string(second.NoteID) != `23` || third.Timestamp != "" || third.RouteDestinationID != "" || string(third.NoteID) != "null" || string(third.Member) != "null" {
		t.Fatal("feed order, numeric variants or null fields changed")
	}
	for _, response := range []string{`{"results":null}`, `{}`, `null`} {
		service, _ := newFeedFixture(nil, response)
		if page, err := service.GetFeed(nil); err != nil || page == nil || page.Results != nil {
			t.Fatalf("absent results changed: %v", err)
		}
	}
}

type feedBody struct {
	io.Reader
	closed bool
}

func (body *feedBody) Close() error { body.closed = true; return nil }

type feedReadError struct{}

func (feedReadError) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestActivityFeedErrors(t *testing.T) {
	failure := errors.New("synthetic feed transport failure")
	for _, tc := range []struct {
		name, response string
		status         int
		want           error
		message        string
	}{
		{"transport", "", 0, failure, ""},
		{"read", "partial", 200, io.ErrUnexpectedEOF, ""},
		{"status", "unavailable", 503, route4me.InvalidStatusCode, ""},
		{"no content", "", 204, route4me.InvalidStatusCode, ""},
		{"API", `{"errors":["synthetic rejection"]}`, 400, nil, "synthetic rejection"},
		{"JSON", `{`, 200, nil, ""},
		{"trailing JSON", `{} {}`, 200, nil, ""},
		{"wrong envelope", `[]`, 200, nil, ""},
		{"wrong results", `{"results":{}}`, 200, nil, ""},
		{"invalid timestamp", `{"results":[{"activity_timestamp":"invalid"}]}`, 200, nil, ""},
		{"partial records", `{"results":[{"activity_id":"event-a"},{"route_destination_id":false}]}`, 200, nil, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service, fixture := newFeedFixture(nil, tc.response)
			fixture.status = tc.status
			body := &feedBody{Reader: strings.NewReader(tc.response)}
			fixture.body = body
			if tc.name == "transport" {
				fixture.err = failure
			}
			if tc.name == "read" {
				body.Reader = io.MultiReader(body.Reader, feedReadError{})
			}
			page, err := service.GetFeed(nil)
			if page != nil || err == nil || fixture.calls != 1 || (tc.want != nil && !errors.Is(err, tc.want)) || (tc.message != "" && err.Error() != tc.message) {
				t.Fatalf("unexpected feed failure: %v", err)
			}
			if tc.name != "transport" && !body.closed {
				t.Fatal("feed response body was not closed")
			}
		})
	}
}

func TestActivityFeedPreservesLegacyGet(t *testing.T) {
	service, fixture := newFeedFixture(url.Values{"activity_type": {"user_message"}}, `{"results":[{"activity_id":"legacy-event","activity_timestamp":17,"route_destination_id":"legacy-route"}],"total":1}`)
	fixture.path = "/api/get_activities.php"
	items, err := service.Get(&activity.Query{Type: activity.UserMessage})
	if err != nil || len(items) != 1 || items[0].Timestamp != 17 || items[0].RouteID != "legacy-route" || fixture.calls != 1 {
		t.Fatalf("legacy Get wire contract changed: %v", err)
	}
}

func ExampleService_GetFeed() {
	// The transport is synthetic; no provider requests are made.
	service, _ := newFeedFixture(nil, `{"results":[{"activity_id":"event-1","activity_type":"user_message"}],"total":1}`)
	page, err := service.GetFeed(nil)
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, item := range page.Results {
		fmt.Println(item.ID, item.Type)
	}
	// Output: event-1 user_message
}

func ExampleService_GetFeed_byType() {
	service, _ := newFeedFixture(url.Values{"activity_type": {"insert-destination"}}, `{"results":[{"activity_id":"event-2","activity_type":"insert-destination"}],"total":1}`)
	page, err := service.GetFeed(&activity.FeedQuery{Type: activity.InsertDestination})
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, item := range page.Results {
		fmt.Println(item.ID, item.Type)
	}
	// Output: event-2 insert-destination
}

func ExampleService_GetFeed_byRoute() {
	service, _ := newFeedFixture(url.Values{"route_id": {"route-1"}, "activity_type": {"delete-destination"}}, `{"results":[{"activity_id":"event-3","activity_type":"delete-destination","route_id":"route-1","route_destination_id":"17"}],"total":1}`)
	page, err := service.GetFeed(&activity.FeedQuery{RouteID: "route-1", Type: activity.DeleteDestination})
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, item := range page.Results {
		fmt.Println(item.RouteID, item.Type, item.RouteDestinationID)
	}
	// Output: route-1 delete-destination 17
}
