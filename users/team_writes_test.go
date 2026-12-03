package users_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/users"
)

type teamWriteFixture struct {
	method, path, body, response string
	status                       int
	transportErr                 error
	responseBody                 io.ReadCloser
	calls                        int
	query                        url.Values
}

func teamWriteJSON(reader io.Reader) (interface{}, error) {
	decoder := json.NewDecoder(reader)
	decoder.UseNumber()
	var value interface{}
	if err := decoder.Decode(&value); err != nil {
		return nil, err
	}
	if err := decoder.Decode(new(interface{})); err != io.EOF {
		return nil, errors.New("unexpected data after team request")
	}
	return value, nil
}

// This transport validates the whole request and never delegates to a network
// transport. All names, credentials and responses in these fixtures are synthetic.
func (fixture *teamWriteFixture) RoundTrip(request *http.Request) (*http.Response, error) {
	fixture.calls++
	if request.Body != nil {
		defer request.Body.Close()
	}
	wantQuery := url.Values{"api_key": {"example-key"}, "format": {"json"}}
	for key, values := range fixture.query {
		wantQuery[key] = values
	}
	if fixture.calls != 1 || request.Method != fixture.method || request.URL.Scheme != "https" || request.URL.Host != "example.invalid" ||
		request.URL.EscapedPath() != fixture.path || request.Header.Get("Content-Type") != "application/json" ||
		!reflect.DeepEqual(request.URL.Query(), wantQuery) || request.Body == nil {
		return nil, errors.New("unexpected team write request")
	}
	body, err := io.ReadAll(request.Body)
	if err != nil || request.ContentLength != int64(len(body)) {
		return nil, errors.New("unexpected team request body length")
	}
	got, err := teamWriteJSON(strings.NewReader(string(body)))
	if err != nil {
		return nil, err
	}
	want, err := teamWriteJSON(strings.NewReader(fixture.body))
	if err != nil || !reflect.DeepEqual(got, want) {
		return nil, errors.New("unexpected team request fields")
	}
	if fixture.transportErr != nil {
		return nil, fixture.transportErr
	}
	responseBody := fixture.responseBody
	if responseBody == nil {
		responseBody = io.NopCloser(strings.NewReader(fixture.response))
	}
	return &http.Response{StatusCode: fixture.status, Body: responseBody, Request: request}, nil
}

func newTeamWriteFixture(method, suffix, body, response string) (*users.V5Service, *teamWriteFixture) {
	fixture := &teamWriteFixture{method: method, path: "/modules" + teamPath + suffix, body: body, response: response, status: http.StatusOK}
	service := users.NewV5ServiceWithOptions("example-key", time.Second, "https://example.invalid/modules")
	service.Client.Client.Transport = fixture
	return service, fixture
}

func TestTeamWritesOptionalFields(t *testing.T) {
	empty, zero, integer, disabled := "", 0.0, int64(0), false
	memberType, ownerID := users.SubAccountDriver, int64(9007199254740993)
	params := &users.TeamUserParams{
		NewPassword: &empty, NewPicture: &empty, FirstName: &empty, LastName: &empty, Email: &empty, Company: &empty,
		Type: &memberType, OwnerID: &ownerID, Phone: &empty, DateOfBirth: &empty, RegionStateID: &integer, RegionCountryID: &integer,
		DriverHourlyRate: &zero, HideRoutedAddresses: &disabled, HideVisitedAddresses: &disabled, HideNonFutureRoutes: &disabled,
		ReadOnly: &disabled, ShowSubuserAddresses: &disabled, ShowSubuserOrders: &disabled, ShowAllDrivers: &disabled, ShowAllVehicles: &disabled,
		DisplayMaxRoutesFutureDays: json.RawMessage(`0`), VendorID: &integer, DrivingRate: &zero, WorkingRate: &zero, MileRate: &zero, IdlingRate: &zero, Timezone: &empty,
	}
	want := `{"new_password":"","new_member_picture":"","member_first_name":"","member_last_name":"","member_email":"","member_company":"","member_type":"SUB_ACCOUNT_DRIVER","OWNER_MEMBER_ID":9007199254740993,"member_phone":"","date_of_birth":"","user_reg_state_id":0,"user_reg_country_id":0,"DriverHourlyRate":0,"HIDE_ROUTED_ADDRESSES":false,"HIDE_VISITED_ADDRESSES":false,"HIDE_NONFUTURE_ROUTES":false,"READONLY_USER":false,"SHOW_SUSR_ADDR":false,"SHOW_SUSR_ORDERS":false,"SHOW_ALL_DRIVERS":false,"SHOW_ALL_VEHICLES":false,"display_max_routes_future_days":0,"vendor_id":0,"driving_rate":0,"working_rate":0,"mile_rate":0,"idling_rate":0,"timezone":""}`
	before, err := json.Marshal(params)
	if err != nil {
		t.Fatal(err)
	}
	for _, method := range []string{http.MethodPost, http.MethodPatch} {
		for _, populated := range []bool{false, true} {
			body, input := `{}`, &users.TeamUserParams{}
			if populated {
				body, input = want, params
			}
			suffix := ""
			if method == http.MethodPatch {
				suffix = "/9007199254740993"
			}
			service, fixture := newTeamWriteFixture(method, suffix, body, `{"member_id":9007199254740993,"READONLY_USER":false}`)
			var user *users.TeamUser
			var err error
			if method == http.MethodPost {
				user, err = service.CreateTeamUser(input)
			} else {
				user, err = service.UpdateTeamUser(ownerID, input)
			}
			if err != nil || user == nil || user.ID != "9007199254740993" || user.ReadOnly == nil || *user.ReadOnly || fixture.calls != 1 {
				t.Fatalf("%s returned %v after %d requests", method, err, fixture.calls)
			}
		}
	}
	after, err := json.Marshal(params)
	if err != nil || string(before) != string(after) || ownerID != 9007199254740993 {
		t.Fatal("input parameters were mutated")
	}
	service, _ := newTeamWriteFixture(http.MethodPatch, "/17", `{"display_max_routes_future_days":false}`, `{"member_id":17}`)
	if _, err := service.UpdateTeamUser(17, &users.TeamUserParams{DisplayMaxRoutesFutureDays: json.RawMessage(`false`)}); err != nil {
		t.Fatal(err)
	}
}

func TestTeamWritesResponses(t *testing.T) {
	for _, method := range []string{http.MethodPost, http.MethodPatch} {
		for _, response := range []string{sampleTeamUser, "[" + sampleTeamUser + "]", "[]", "[{},{}]", "null", "{}", "{"} {
			suffix := ""
			if method == http.MethodPatch {
				suffix = "/17"
			}
			service, _ := newTeamWriteFixture(method, suffix, `{}`, response)
			var user *users.TeamUser
			var err error
			if method == http.MethodPost {
				user, err = service.CreateTeamUser(&users.TeamUserParams{})
			} else {
				user, err = service.UpdateTeamUser(17, &users.TeamUserParams{})
			}
			if strings.Contains(response, "member_id") {
				if err != nil || user == nil || user.ID != "9007199254740993" || user.FirstName != "Sam" || string(user.DriverHourlyRate) != `"12.50"` {
					t.Fatalf("single user decoding changed: %v", err)
				}
			} else if user != nil || err == nil {
				t.Fatal("invalid single-user response was accepted")
			}
		}
	}
}

func TestTeamWritesInvalidInput(t *testing.T) {
	service, fixture := newTeamWriteFixture("", "", `{}`, "")
	if user, err := service.CreateTeamUser(nil); user != nil || err == nil {
		t.Fatal("nil create parameters were accepted")
	}
	if user, err := service.UpdateTeamUser(17, nil); user != nil || err == nil {
		t.Fatal("nil update parameters were accepted")
	}
	for _, id := range []int64{0, -1} {
		if user, err := service.UpdateTeamUser(id, &users.TeamUserParams{}); user != nil || err == nil {
			t.Fatal("invalid member ID was accepted")
		}
	}
	invalidRate := math.NaN()
	for _, input := range []*users.TeamUserParams{
		{DisplayMaxRoutesFutureDays: json.RawMessage(`{`)}, {DrivingRate: &invalidRate},
	} {
		if user, err := service.CreateTeamUser(input); user != nil || err == nil {
			t.Fatal("unencodable parameters were accepted")
		}
	}
	if fixture.calls != 0 {
		t.Fatal("invalid input sent a request")
	}
}

type teamWriteBody struct {
	io.Reader
	closed bool
}

func (body *teamWriteBody) Close() error { body.closed = true; return nil }

type teamWriteReadFailure struct{}

func (teamWriteReadFailure) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestTeamWritesErrors(t *testing.T) {
	failure := errors.New("synthetic team transport failure")
	for _, method := range []string{http.MethodPost, http.MethodPatch} {
		for _, tc := range []struct {
			name, response string
			status         int
			want           error
			message        string
		}{
			{"transport", "", 0, failure, ""},
			{"read", "", 200, io.ErrUnexpectedEOF, ""},
			{"status", "unavailable", 503, route4me.InvalidStatusCode, ""},
			{"created", `{"member_id":17}`, 201, route4me.InvalidStatusCode, ""},
			{"empty", "", 204, route4me.InvalidStatusCode, ""},
			{"API error", `{"errors":["synthetic rejection"]}`, 406, nil, "synthetic rejection"},
		} {
			suffix := ""
			if method == http.MethodPatch {
				suffix = "/17"
			}
			service, fixture := newTeamWriteFixture(method, suffix, `{}`, tc.response)
			fixture.status = tc.status
			body := &teamWriteBody{Reader: strings.NewReader(tc.response)}
			fixture.responseBody = body
			if tc.name == "transport" {
				fixture.transportErr = failure
			}
			if tc.name == "read" {
				body.Reader = io.MultiReader(strings.NewReader("partial"), teamWriteReadFailure{})
			}
			var user *users.TeamUser
			var err error
			if method == http.MethodPost {
				user, err = service.CreateTeamUser(&users.TeamUserParams{})
			} else {
				user, err = service.UpdateTeamUser(17, &users.TeamUserParams{})
			}
			if user != nil || err == nil || fixture.calls != 1 || (tc.want != nil && !errors.Is(err, tc.want)) || (tc.message != "" && err.Error() != tc.message) {
				t.Fatalf("%s %s error = %v", method, tc.name, err)
			}
			if tc.name != "transport" && !body.closed {
				t.Fatal("response body was not closed")
			}
		}
	}
}

func ExampleV5Service_CreateTeamUser() {
	service, _ := newTeamWriteFixture(http.MethodPost, "",
		`{"new_password":"example-only-password","member_first_name":"Sam","member_last_name":"Example","member_email":"sam@example.invalid","member_type":"SUB_ACCOUNT_DRIVER"}`,
		`{"member_id":17,"member_first_name":"Sam","member_type":"SUB_ACCOUNT_DRIVER"}`)
	password, firstName, lastName, email, memberType := "example-only-password", "Sam", "Example", "sam@example.invalid", users.SubAccountDriver
	user, err := service.CreateTeamUser(&users.TeamUserParams{
		NewPassword: &password, FirstName: &firstName, LastName: &lastName, Email: &email, Type: &memberType,
	})
	if err != nil {
		fmt.Println("Create team user failed:", err)
		return
	}
	fmt.Println(user.ID, user.FirstName)
	// Output: 17 Sam
}

func ExampleV5Service_UpdateTeamUser() {
	service, _ := newTeamWriteFixture(http.MethodPatch, "/17", `{"member_phone":"","READONLY_USER":false,"driving_rate":0}`,
		`{"member_id":17,"member_phone":"","READONLY_USER":false,"driving_rate":0}`)
	phone, readOnly, rate := "", false, 0.0
	user, err := service.UpdateTeamUser(17, &users.TeamUserParams{Phone: &phone, ReadOnly: &readOnly, DrivingRate: &rate})
	if err != nil {
		fmt.Println("Update team user failed:", err)
		return
	}
	fmt.Println("Updated member", user.ID)
	// Output: Updated member 17
}
