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

type v5ActivitiesFixture struct {
	query        url.Values
	response     string
	status       int
	transportErr error
	body         io.ReadCloser
	calls        int
}

func (fixture *v5ActivitiesFixture) RoundTrip(request *http.Request) (*http.Response, error) {
	fixture.calls++
	if request.Body != nil {
		defer request.Body.Close()
		body, err := io.ReadAll(request.Body)
		if err != nil || len(body) != 0 {
			return nil, fmt.Errorf("unexpected activity request body")
		}
	}
	if request.Method != http.MethodGet || request.URL.Scheme != "https" || request.URL.Host != "example.invalid" || request.URL.Path != "/modules/api/v5.0/activity/feed" || request.ContentLength != 0 || request.Header.Get("Authorization") != "" || !reflect.DeepEqual(request.URL.Query(), fixture.query) {
		return nil, fmt.Errorf("unexpected v5 activity request")
	}
	if fixture.transportErr != nil {
		return nil, fixture.transportErr
	}
	body := fixture.body
	if body == nil {
		body = io.NopCloser(strings.NewReader(fixture.response))
	}
	return &http.Response{StatusCode: fixture.status, Body: body, Request: request}, nil
}

func newV5ActivitiesFixture(query url.Values, response string) (*activity.V5Service, *v5ActivitiesFixture) {
	if query == nil {
		query = url.Values{}
	}
	query.Set("api_key", "example-key")
	query.Set("format", "json")
	fixture := &v5ActivitiesFixture{query: query, response: response, status: http.StatusOK}
	service := activity.NewV5ServiceWithOptions("example-key", 17*time.Second, "https://example.invalid/modules")
	service.Client.Client.Transport = fixture
	return service, fixture
}

func ExampleV5Service_GetActivities() {
	// Use activity.NewV5Service(apiKey) for account requests. This example
	// uses a strict in-memory transport and retrieves only the requested page.
	service, _ := newV5ActivitiesFixture(url.Values{"offset": []string{"0"}, "limit": []string{"2"}},
		`{"results":[{"activity_id":"activity-1","activity_type":"route-optimized","activity_message":"Delivery route planned."}],"total":10}`)
	offset, limit := uint(0), uint(2)
	page, err := service.GetActivities(&activity.V5ActivityQuery{Offset: &offset, Limit: &limit})
	if err != nil {
		fmt.Println("Activity listing failed:", err)
		return
	}
	if page == nil {
		fmt.Println("No activity page returned")
		return
	}
	fmt.Printf("Received %d of %d activities\n", len(page.Results), page.Total)
	for _, item := range page.Results {
		fmt.Printf("%s: %s\n", item.ID, item.Message)
	}
	// Output:
	// Received 1 of 10 activities
	// activity-1: Delivery route planned.
}

func TestV5ActivitiesRequest(t *testing.T) {
	defaultService := activity.NewV5Service("example-key")
	if defaultService.Client == nil || defaultService.Client.Client == nil || defaultService.Client.BaseURL != activity.V5BaseURL || defaultService.Client.APIKey != "example-key" || defaultService.Client.Client.Timeout != route4me.DefaultTimeout {
		t.Fatal("unexpected default service options")
	}
	zero, offset, limit := uint(0), uint(7), uint(40)
	for _, tc := range []struct {
		name  string
		input *activity.V5ActivityQuery
		query url.Values
	}{
		{"nil", nil, nil},
		{"defaults", &activity.V5ActivityQuery{}, nil},
		{"zero", &activity.V5ActivityQuery{Offset: &zero, Limit: &zero}, url.Values{"offset": []string{"0"}, "limit": []string{"0"}}},
		{"offset", &activity.V5ActivityQuery{Offset: &offset}, url.Values{"offset": []string{"7"}}},
		{"limit", &activity.V5ActivityQuery{Limit: &limit}, url.Values{"limit": []string{"40"}}},
		{"both", &activity.V5ActivityQuery{Offset: &offset, Limit: &limit}, url.Values{"offset": []string{"7"}, "limit": []string{"40"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before, err := json.Marshal(tc.input)
			if err != nil {
				t.Fatal(err)
			}
			service, fixture := newV5ActivitiesFixture(tc.query, `{"results":[],"total":0}`)
			client := service.Client.Client
			page, err := service.GetActivities(tc.input)
			if err != nil || page == nil || page.Results == nil || len(page.Results) != 0 || page.Total != 0 || fixture.calls != 1 {
				t.Fatalf("GetActivities = %+v, %v; calls = %d", page, err, fixture.calls)
			}
			after, err := json.Marshal(tc.input)
			if err != nil || string(before) != string(after) {
				t.Fatal("query changed")
			}
			if service.Client.Client != client || client.Transport != fixture || client.Timeout != 17*time.Second {
				t.Fatal("configured client, transport or timeout changed")
			}
		})
	}
}

func TestV5ActivitiesResponse(t *testing.T) {
	service, fixture := newV5ActivitiesFixture(nil,
		`{"results":[{"activity_id":"activity-1","member_id":9007199254740993,"activity_timestamp":1767225600.125,"activity_type":"route-optimized","activity_message":"Synthetic activity.","route_id":"route-1","route_destination_id":9007199254740995,"note_id":"note-1","member":{"member_id":"9007199254740993","member_first_name":"Example","member_last_name":"Driver","member_email":"driver@example.invalid"}},{"activity_id":"activity-2","member_id":0,"activity_timestamp":0,"activity_type":"future-type","route_destination_id":null,"note_id":null,"member":null}],"total":9223372036854775807}`)
	page, err := service.GetActivities(nil)
	if err != nil || page == nil || len(page.Results) != 2 || page.Total != 9223372036854775807 || fixture.calls != 1 {
		t.Fatalf("page = %+v, %v; calls = %d", page, err, fixture.calls)
	}
	destination, note := json.Number("9007199254740995"), "note-1"
	want := []activity.V5Activity{
		{ID: "activity-1", MemberID: "9007199254740993", Timestamp: "1767225600.125", Type: activity.RouteOptimized, Message: "Synthetic activity.", RouteID: "route-1", RouteDestinationID: &destination, NoteID: &note,
			Member: &activity.V5ActivityMember{ID: "9007199254740993", FirstName: "Example", LastName: "Driver", Email: "driver@example.invalid"}},
		{ID: "activity-2", MemberID: "0", Timestamp: "0", Type: "future-type"},
	}
	if !reflect.DeepEqual(page.Results, want) {
		t.Fatalf("activity fields = %+v, want %+v", page.Results, want)
	}
	for _, response := range []string{`{"results":null,"total":0}`, `{}`, `null`} {
		service, _ = newV5ActivitiesFixture(nil, response)
		page, err = service.GetActivities(nil)
		if err != nil || (response == "null" && page != nil) || (response != "null" && (page == nil || page.Results != nil || page.Total != 0)) {
			t.Fatalf("absent result = %+v, %v", page, err)
		}
	}
}

type v5ActivitiesBody struct {
	reader io.Reader
	closed bool
}

func (body *v5ActivitiesBody) Read(p []byte) (int, error) { return body.reader.Read(p) }
func (body *v5ActivitiesBody) Close() error               { body.closed = true; return nil }

type v5ActivitiesReadFailure struct{}

func (v5ActivitiesReadFailure) Read(p []byte) (int, error) {
	return copy(p, "{"), io.ErrUnexpectedEOF
}

func TestV5ActivitiesErrors(t *testing.T) {
	transportError := errors.New("synthetic activity transport failure")
	for _, tc := range []struct {
		name, response string
		status         int
		readFailure    bool
	}{
		{"transport", "", 0, false},
		{"HTTP", `<html>synthetic rejection</html>`, http.StatusBadGateway, false},
		{"API", `{"errors":["synthetic denial","invalid page"]}`, http.StatusNotAcceptable, false},
		{"created status", `{"results":[]}`, http.StatusCreated, false},
		{"no content", "", http.StatusNoContent, false},
		{"JSON", `{`, http.StatusOK, false},
		{"trailing JSON", `{"results":[]} {}`, http.StatusOK, false},
		{"wrong envelope", `[]`, http.StatusOK, false},
		{"wrong results", `{"results":{}}`, http.StatusOK, false},
		{"wrong total", `{"results":[],"total":"invalid"}`, http.StatusOK, false},
		{"partial records", `{"results":[{"activity_id":"one"},{"member_id":"invalid"}]}`, http.StatusOK, false},
		{"read", "", http.StatusOK, true},
		{"HTTP read", "", http.StatusBadGateway, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service, fixture := newV5ActivitiesFixture(nil, tc.response)
			fixture.status = tc.status
			body := &v5ActivitiesBody{reader: strings.NewReader(tc.response)}
			fixture.body = body
			if tc.readFailure {
				body.reader = v5ActivitiesReadFailure{}
			}
			if tc.name == "transport" {
				fixture.transportErr = transportError
			}
			page, err := service.GetActivities(nil)
			if err == nil || page != nil || fixture.calls != 1 {
				t.Fatalf("error result = %v, %v; calls = %d", page, err, fixture.calls)
			}
			if tc.name != "transport" && !body.closed {
				t.Fatal("response body was not closed")
			}
			switch {
			case tc.name == "transport":
				if !errors.Is(err, transportError) {
					t.Fatalf("transport error lost: %v", err)
				}
			case tc.name == "API":
				if err.Error() != "synthetic denial,invalid page" {
					t.Fatalf("API errors changed: %v", err)
				}
			case tc.status != http.StatusOK:
				if !errors.Is(err, route4me.InvalidStatusCode) {
					t.Fatalf("shared-client status error changed: %v", err)
				}
			case tc.readFailure:
				if !errors.Is(err, io.ErrUnexpectedEOF) {
					t.Fatalf("read error lost: %v", err)
				}
			case tc.name == "JSON" || tc.name == "trailing JSON":
				var syntaxError *json.SyntaxError
				if !errors.As(err, &syntaxError) {
					t.Fatalf("JSON error lost: %v", err)
				}
			}
		})
	}
}
