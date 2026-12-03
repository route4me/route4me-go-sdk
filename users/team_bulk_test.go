package users_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/users"
)

func newTeamBulkFixture(query url.Values, body, response string) (*users.V5Service, *teamWriteFixture) {
	service, fixture := newTeamWriteFixture(http.MethodPost, "", body, response)
	fixture.path = "/modules/api/v5.0/team/bulk-insert"
	fixture.query = query
	return service, fixture
}

func TestTeamBulkRequest(t *testing.T) {
	empty, disabled, zero, owner := "", false, 0.0, int64(9007199254740993)
	members := []users.TeamUserParams{
		{FirstName: &empty, OwnerID: &owner, ReadOnly: &disabled, DrivingRate: &zero, DisplayMaxRoutesFutureDays: json.RawMessage(`0`)},
		{DisplayMaxRoutesFutureDays: json.RawMessage(`false`)},
	}
	before, err := json.Marshal(members)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name    string
		options *users.TeamUserBulkOptions
		query   url.Values
	}{
		{"nil options", nil, nil},
		{"default", &users.TeamUserBulkOptions{}, nil},
		{"fail", &users.TeamUserBulkOptions{Conflicts: "fail"}, url.Values{"conflicts": {"fail"}}},
		{"overwrite", &users.TeamUserBulkOptions{Conflicts: "overwrite"}, url.Values{"conflicts": {"overwrite"}}},
		{"skip", &users.TeamUserBulkOptions{Conflicts: "skip"}, url.Values{"conflicts": {"skip"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service, fixture := newTeamBulkFixture(tc.query,
				`{"users":[{"member_first_name":"","OWNER_MEMBER_ID":9007199254740993,"READONLY_USER":false,"driving_rate":0,"display_max_routes_future_days":0},{"display_max_routes_future_days":false}]}`,
				`[{"member_id":9007199254740993,"member_first_name":"Second","READONLY_USER":false},{"member_id":"17","member_first_name":"First","driving_rate":"0.00"}]`)
			var originalOptions users.TeamUserBulkOptions
			if tc.options != nil {
				originalOptions = *tc.options
			}
			result, err := service.BulkCreateTeamUsers(members, tc.options)
			if err != nil || len(result) != 2 || fixture.calls != 1 {
				t.Fatalf("bulk result length %d, error %v, requests %d", len(result), err, fixture.calls)
			}
			if result[0].ID != "9007199254740993" || result[0].FirstName != "Second" || result[0].ReadOnly == nil || *result[0].ReadOnly || result[1].ID != "17" || result[1].FirstName != "First" || string(result[1].DrivingRate) != `"0.00"` {
				t.Fatal("bulk response fields or order changed")
			}
			if tc.options != nil && *tc.options != originalOptions {
				t.Fatal("bulk options were mutated")
			}
		})
	}
	after, err := json.Marshal(members)
	if err != nil || string(before) != string(after) || owner != 9007199254740993 {
		t.Fatal("bulk member inputs were mutated")
	}
}

func TestTeamBulkEmptyResponse(t *testing.T) {
	service, fixture := newTeamBulkFixture(url.Values{"conflicts": {"skip"}}, `{"users":[{}]}`, `[]`)
	body := &teamWriteBody{Reader: strings.NewReader(`[]`)}
	fixture.responseBody = body
	result, err := service.BulkCreateTeamUsers([]users.TeamUserParams{{}}, &users.TeamUserBulkOptions{Conflicts: "skip"})
	if err != nil || result == nil || len(result) != 0 || fixture.calls != 1 || !body.closed {
		t.Fatalf("empty bulk response changed: %v", err)
	}
}

func TestTeamBulkInvalidInput(t *testing.T) {
	service, fixture := newTeamBulkFixture(nil, `{"users":[]}`, `[]`)
	for _, members := range [][]users.TeamUserParams{nil, {}} {
		if result, err := service.BulkCreateTeamUsers(members, nil); result != nil || err == nil {
			t.Fatal("empty member list was accepted")
		}
	}
	invalidRate := math.NaN()
	for _, member := range []users.TeamUserParams{
		{DisplayMaxRoutesFutureDays: json.RawMessage(`{`)}, {DrivingRate: &invalidRate},
	} {
		if result, err := service.BulkCreateTeamUsers([]users.TeamUserParams{member}, nil); result != nil || err == nil {
			t.Fatal("unencodable bulk member was accepted")
		}
	}
	if fixture.calls != 0 {
		t.Fatal("invalid input reached the transport")
	}
}

func TestTeamBulkErrors(t *testing.T) {
	failure := errors.New("synthetic team bulk transport failure")
	for _, tc := range []struct {
		name, response string
		status         int
		want           error
		message        string
	}{
		{"transport", "", 0, failure, ""},
		{"read", "", 200, io.ErrUnexpectedEOF, ""},
		{"status", "unavailable", 503, route4me.InvalidStatusCode, ""},
		{"created", `[]`, 201, route4me.InvalidStatusCode, ""},
		{"no content", "", 204, route4me.InvalidStatusCode, ""},
		{"API error", `{"errors":["synthetic conflict"]}`, 406, nil, "synthetic conflict"},
		{"JSON", `[`, 200, nil, ""},
		{"object response", `{"member_id":17}`, 200, nil, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service, fixture := newTeamBulkFixture(nil, `{"users":[{}]}`, tc.response)
			fixture.status = tc.status
			body := &teamWriteBody{Reader: strings.NewReader(tc.response)}
			fixture.responseBody = body
			if tc.name == "transport" {
				fixture.transportErr = failure
			}
			if tc.name == "read" {
				body.Reader = io.MultiReader(strings.NewReader("partial"), teamWriteReadFailure{})
			}
			result, err := service.BulkCreateTeamUsers([]users.TeamUserParams{{}}, nil)
			if result != nil || err == nil || fixture.calls != 1 || (tc.want != nil && !errors.Is(err, tc.want)) || (tc.message != "" && err.Error() != tc.message) {
				t.Fatalf("unexpected bulk failure: %v", err)
			}
			if tc.name != "transport" && !body.closed {
				t.Fatal("bulk response body was not closed")
			}
			if tc.name == "JSON" {
				var syntaxErr *json.SyntaxError
				if !errors.As(err, &syntaxErr) {
					t.Fatalf("syntax error changed: %v", err)
				}
			}
			if tc.name == "object response" {
				var typeErr *json.UnmarshalTypeError
				if !errors.As(err, &typeErr) {
					t.Fatalf("response type error changed: %v", err)
				}
			}
		})
	}
}

func ExampleV5Service_BulkCreateTeamUsers() {
	// Use users.NewV5Service(apiKey) for account requests. This example uses a
	// strict in-memory transport with synthetic users and credentials.
	service, _ := newTeamBulkFixture(url.Values{"conflicts": {"skip"}},
		`{"users":[{"new_password":"example-only-password","member_first_name":"Sam","member_email":"sam@example.invalid","member_type":"SUB_ACCOUNT_DRIVER"},{"new_password":"example-only-password","member_first_name":"Lee","member_email":"lee@example.invalid","member_type":"SUB_ACCOUNT_DRIVER"}]}`,
		`[{"member_id":41,"member_first_name":"Sam"},{"member_id":42,"member_first_name":"Lee"}]`)
	password, sam, lee, samEmail, leeEmail, memberType := "example-only-password", "Sam", "Lee", "sam@example.invalid", "lee@example.invalid", users.SubAccountDriver
	result, err := service.BulkCreateTeamUsers([]users.TeamUserParams{
		{NewPassword: &password, FirstName: &sam, Email: &samEmail, Type: &memberType},
		{NewPassword: &password, FirstName: &lee, Email: &leeEmail, Type: &memberType},
	}, &users.TeamUserBulkOptions{Conflicts: "skip"})
	if err != nil {
		fmt.Println("Bulk team creation failed:", err)
		return
	}
	for _, member := range result {
		fmt.Println(member.ID, member.FirstName)
	}
	// Output:
	// 41 Sam
	// 42 Lee
}
