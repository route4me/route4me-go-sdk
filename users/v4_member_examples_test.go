package users_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/users"
)

func newV4MemberFixture(method, payload, response string) (*users.Service, *memberEditFixture) {
	service, fixture := newMemberEditFixture("/api.v4/user.php", payload, response)
	fixture.method = method
	fixture.query.Set("format", "json")
	// Select the published v4 host explicitly. The strict transport handles every
	// request in memory and cannot create or delete an actual member.
	service.Client.BaseURL = "https://api.route4me.com"
	fixture.baseURL, _ = url.Parse(service.Client.BaseURL)
	return service, fixture
}

func TestV4MemberExamplesRequests(t *testing.T) {
	for _, baseURL := range []string{"https://api.route4me.com", "https://members.invalid/custom"} {
		t.Run(baseURL, func(t *testing.T) {
			input := &users.MemberBase{
				FirstName: "Synthetic \"A\" & + 雪", LastName: "Example", Type: users.SubAccountDriver,
				Email: "synthetic@example.invalid", Password: "synthetic-password", PreferredUnits: "mi",
			}
			const payload = `{"member_first_name":"Synthetic \"A\" & + 雪","member_last_name":"Example","member_type":"SUB_ACCOUNT_DRIVER","member_email":"synthetic@example.invalid","member_password":"synthetic-password","preferred_units":"mi"}`
			service, fixture := newV4MemberFixture(http.MethodPost, payload, `{"member_id":"9007199254740993","OWNER_MEMBER_ID":"17","member_first_name":"Synthetic","member_type":"SUB_ACCOUNT_DRIVER"}`)
			service.Client.BaseURL = baseURL
			fixture.baseURL, _ = url.Parse(baseURL)
			client, before := service.Client.Client, *input
			member, err := service.Register(input)
			if err != nil || member == nil || member.ID != 9007199254740993 || member.OwnerID != 17 || member.FirstName != "Synthetic" || member.Type != users.SubAccountDriver || *input != before || fixture.calls != 1 || !fixture.body.closed || service.Client.Client != client {
				t.Fatal("member creation request, response or input ownership changed")
			}
			for _, acknowledged := range []bool{false, true} {
				service, fixture := newV4MemberFixture(http.MethodDelete, `{"member_id":9007199254740993}`, fmt.Sprintf(`{"status":%t}`, acknowledged))
				service.Client.BaseURL = baseURL
				fixture.baseURL, _ = url.Parse(baseURL)
				status, err := service.Delete(9007199254740993)
				if err != nil || status != acknowledged || fixture.calls != 1 || !fixture.body.closed {
					t.Fatal("numeric member ID or deletion acknowledgment changed")
				}
			}
		})
	}
}

func TestV4MemberExamplesErrors(t *testing.T) {
	for _, operation := range []struct {
		name, method, payload string
		call                  func(*users.Service) error
	}{
		{"create", http.MethodPost, `{"member_first_name":"Synthetic"}`, func(s *users.Service) error {
			_, err := s.Register(&users.MemberBase{FirstName: "Synthetic"})
			return err
		}},
		{"delete", http.MethodDelete, `{"member_id":101}`, func(s *users.Service) error {
			_, err := s.Delete(101)
			return err
		}},
	} {
		for _, failure := range []string{"http", "api", "json", "read", "transport"} {
			t.Run(operation.name+"/"+failure, func(t *testing.T) {
				service, fixture := newV4MemberFixture(operation.method, operation.payload, "")
				transportError := errors.New("synthetic transport failure")
				switch failure {
				case "http":
					fixture.status = http.StatusInternalServerError
					fixture.body.Reader = strings.NewReader("synthetic refusal")
				case "api":
					fixture.status = http.StatusForbidden
					fixture.body.Reader = strings.NewReader(`{"errors":["synthetic refusal"]}`)
				case "json":
					fixture.body.Reader = strings.NewReader("{")
				case "read":
					fixture.body.Reader = appLicenseReadError{}
				case "transport":
					fixture.transportError = transportError
				}
				err := operation.call(service)
				if err == nil || fixture.calls != 1 || (failure != "transport" && !fixture.body.closed) {
					t.Fatal("failure lost or response not closed")
				}
				switch failure {
				case "http":
					if err != route4me.InvalidStatusCode {
						t.Fatal("HTTP error behavior changed")
					}
				case "api":
					if err.Error() != "synthetic refusal" {
						t.Fatal("API error behavior changed")
					}
				case "json":
					var syntax *json.SyntaxError
					if !errors.As(err, &syntax) {
						t.Fatal("JSON error type changed")
					}
				case "read":
					if !errors.Is(err, io.ErrUnexpectedEOF) {
						t.Fatal("read error cause changed")
					}
				case "transport":
					if !errors.Is(err, transportError) {
						t.Fatal("transport error cause changed")
					}
				}
			})
		}
	}
}

func ExampleService_Register() {
	// Register creates a v4 member. This example uses a synthetic transport and
	// placeholders; no member is created and no credential is sent to a provider.
	service, _ := newV4MemberFixture(http.MethodPost,
		`{"member_first_name":"Sam","member_last_name":"Example","member_type":"SUB_ACCOUNT_DRIVER","member_email":"sam@example.invalid","member_password":"synthetic-password"}`,
		`{"member_id":"101","member_first_name":"Sam","member_type":"SUB_ACCOUNT_DRIVER"}`)
	member, err := service.Register(&users.MemberBase{
		FirstName: "Sam", LastName: "Example", Type: users.SubAccountDriver,
		Email: "sam@example.invalid", Password: "synthetic-password",
	})
	if err != nil {
		fmt.Println("Member creation failed")
		return
	}
	fmt.Printf("Returned member: %d %s (%s)\n", member.ID, member.FirstName, member.Type)
	// Output: Returned member: 101 Sam (SUB_ACCOUNT_DRIVER)
}

func ExampleService_Delete() {
	// The existing member ID is sent as a JSON number, without a lookup first.
	// The strict synthetic fixture prevents any real member deletion.
	service, _ := newV4MemberFixture(http.MethodDelete, `{"member_id":101}`, `{"status":true}`)
	acknowledged, err := service.Delete(101)
	if err != nil {
		fmt.Println("Member deletion failed")
		return
	}
	fmt.Println("Acknowledged:", acknowledged)
	// Output: Acknowledged: true
}
