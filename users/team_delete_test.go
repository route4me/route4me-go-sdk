package users_test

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
	"github.com/route4me/route4me-go-sdk/users"
)

type teamDeleteFixture struct {
	id, response string
	status       int
	transportErr error
	body         io.ReadCloser
	calls        int
}

// This fixture verifies the complete request and never delegates to a network.
func (fixture *teamDeleteFixture) RoundTrip(request *http.Request) (*http.Response, error) {
	fixture.calls++
	if request.Body != nil {
		defer request.Body.Close()
		body, err := io.ReadAll(request.Body)
		if err != nil || len(body) != 0 {
			return nil, errors.New("unexpected team deletion body")
		}
	}
	if fixture.calls != 1 || request.Method != http.MethodDelete || request.URL.Scheme != "https" ||
		request.URL.Host != "example.invalid" || request.URL.EscapedPath() != "/modules"+teamPath+"/"+fixture.id ||
		request.ContentLength != 0 || request.Header.Get("Content-Type") != "" ||
		!reflect.DeepEqual(request.URL.Query(), url.Values{"api_key": {"example-key"}, "format": {"json"}}) {
		return nil, errors.New("unexpected team deletion request")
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

func newTeamDeleteFixture(id, response string) (*users.V5Service, *teamDeleteFixture) {
	service := users.NewV5ServiceWithOptions("example-key", 7*time.Second, "https://example.invalid/modules")
	fixture := &teamDeleteFixture{id: id, response: response, status: http.StatusOK}
	service.Client.Client.Transport = fixture
	return service, fixture
}

func TestTeamDeleteRequestAndResponses(t *testing.T) {
	for _, tc := range []struct {
		name, response string
		count          int
		nilResult      bool
	}{
		{"object", sampleTeamUser, 1, false},
		{"array", "[" + sampleTeamUser + "]", 1, false},
		{"multiple", "[" + sampleTeamUser + `,{"member_id":"17"}]`, 2, false},
		{"empty", `[]`, 0, false},
		{"null", `null`, 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service, fixture := newTeamDeleteFixture("9007199254740993", tc.response)
			client := service.Client.Client
			body := &teamWriteBody{Reader: strings.NewReader(tc.response)}
			fixture.body = body
			result, err := service.DeleteTeamUser(9007199254740993)
			if err != nil || len(result) != tc.count || (result == nil) != tc.nilResult || fixture.calls != 1 || !body.closed {
				t.Fatalf("deletion result length %d, error %v, calls %d", len(result), err, fixture.calls)
			}
			if len(result) > 0 && (result[0].ID != "9007199254740993" || result[0].FirstName != "Sam" || result[0].ReadOnly == nil || *result[0].ReadOnly || string(result[0].DriverHourlyRate) != `"12.50"`) {
				t.Fatal("deleted team user fields changed")
			}
			if len(result) == 2 && result[1].ID != "17" {
				t.Fatal("deletion response order changed")
			}
			if service.Client.Client != client || client.Transport != fixture || client.Timeout != 7*time.Second {
				t.Fatal("configured client, transport or timeout changed")
			}
		})
	}
	service, fixture := newTeamDeleteFixture("", "")
	for _, id := range []int64{0, -1} {
		if result, err := service.DeleteTeamUser(id); result != nil || err == nil {
			t.Fatal("invalid member ID accepted")
		}
	}
	if fixture.calls != 0 {
		t.Fatal("invalid ID reached transport")
	}
}

func TestTeamDeleteErrors(t *testing.T) {
	failure := errors.New("synthetic team deletion transport failure")
	for _, tc := range []struct {
		name, response string
		status         int
		want           error
		message        string
	}{
		{"transport", "", 0, failure, ""},
		{"read", "partial", 200, io.ErrUnexpectedEOF, ""},
		{"not found", "", 404, route4me.InvalidStatusCode, ""},
		{"unavailable", "unavailable", 503, route4me.InvalidStatusCode, ""},
		{"created", `[]`, 201, route4me.InvalidStatusCode, ""},
		{"no content", "", 204, route4me.InvalidStatusCode, ""},
		{"API error", `{"errors":["synthetic rejection"]}`, 406, nil, "synthetic rejection"},
		{"JSON", `{`, 200, nil, ""},
		{"trailing JSON", `[] []`, 200, nil, ""},
		{"wrong type", `42`, 200, nil, ""},
		{"invalid record", `[{"member_id":17},{"member_id":false}]`, 200, nil, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service, fixture := newTeamDeleteFixture("17", tc.response)
			fixture.status = tc.status
			body := &teamWriteBody{Reader: strings.NewReader(tc.response)}
			fixture.body = body
			if tc.name == "transport" {
				fixture.transportErr = failure
			}
			if tc.name == "read" {
				body.Reader = io.MultiReader(body.Reader, teamWriteReadFailure{})
			}
			result, err := service.DeleteTeamUser(17)
			if result != nil || err == nil || fixture.calls != 1 || (tc.want != nil && !errors.Is(err, tc.want)) || (tc.message != "" && err.Error() != tc.message) {
				t.Fatalf("unexpected deletion failure: %v", err)
			}
			if tc.name != "transport" && !body.closed {
				t.Fatal("deletion response body was not closed")
			}
			if tc.name == "JSON" || tc.name == "trailing JSON" {
				var syntaxError *json.SyntaxError
				if !errors.As(err, &syntaxError) {
					t.Fatalf("JSON syntax error changed: %v", err)
				}
			}
		})
	}
}

func ExampleV5Service_DeleteTeamUser() {
	// This example uses a strict synthetic transport and makes no account changes.
	// Use users.NewV5Service(apiKey) for requests to the configured account.
	service, _ := newTeamDeleteFixture("41", `{"member_id":41,"member_first_name":"Sam"}`)
	removed, err := service.DeleteTeamUser(41)
	if err != nil {
		fmt.Println("Team deletion failed:", err)
		return
	}
	fmt.Println("Deletion succeeded")
	for _, member := range removed {
		fmt.Println(member.ID, member.FirstName)
	}
	// Output:
	// Deletion succeeded
	// 41 Sam
}
