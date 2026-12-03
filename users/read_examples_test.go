package users_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"time"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/users"
)

func userReadExample(path string, query url.Values, body string) (*users.Service, func()) {
	query.Set("api_key", "example-key")
	query.Set("format", "json")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != path || !reflect.DeepEqual(r.URL.Query(), query) {
			http.Error(w, "unexpected user request", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, body)
	}))
	client := route4me.NewClientWithOptions("example-key", time.Second, server.URL)
	return &users.Service{Client: client}, server.Close
}

func ExampleService_ValidateSession() {
	// The synthetic server validates the request without contacting the provider.
	service, closeServer := userReadExample("/datafeed/session/validate_session.php",
		url.Values{"session_guid": {"example-session"}, "member_id": {"42"}}, `{"authenticated":true}`)
	defer closeServer()
	authenticated, err := service.ValidateSession("example-session", 42)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("authenticated:", authenticated)
	// Output: authenticated: true
}

func ExampleService_GetSubusers() {
	service, closeServer := userReadExample("/api.v4/user.php", url.Values{},
		`{"results":[{"member_id":"42","member_first_name":"Sam","member_type":"SUB_ACCOUNT_DRIVER"}],"total":1}`)
	defer closeServer()
	members, err := service.GetSubusers()
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, member := range members {
		fmt.Printf("%d: %s (%s)\n", member.ID, member.FirstName, member.Type)
	}
	// Output: 42: Sam (SUB_ACCOUNT_DRIVER)
}

func ExampleService_GetUserByID() {
	service, closeServer := userReadExample("/api.v4/user.php", url.Values{"member_id": {"42"}},
		`{"member_id":"42","member_first_name":"Sam","OWNER_MEMBER_ID":"7"}`)
	defer closeServer()
	member, err := service.GetUserByID(42)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Printf("%d: %s, owner %d\n", member.ID, member.FirstName, member.OwnerID)
	// Output: 42: Sam, owner 7
}

func ExampleService_GetUsers() {
	service, closeServer := userReadExample("/api/member/view_users.php", url.Values{"limit": {"10"}, "offset": {"0"}},
		`[{"member_id":"42","member_first_name":"Sam","phone_number":"555-0100","readonly_user":"1"}]`)
	defer closeServer()
	limit, offset := 10, 0
	members, err := service.GetUsers(&users.UserListQuery{Limit: &limit, Offset: &offset})
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, member := range members {
		fmt.Printf("%s: %s, phone %s\n", member.ID, member.FirstName, member.PhoneNumber)
	}
	// Output: 42: Sam, phone 555-0100
}
