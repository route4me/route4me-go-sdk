package users_test

import (
	"errors"
	"net/http"
	"testing"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/users"
)

func TestOAAccountRegistrationAndStatus(t *testing.T) {
	empty, disabled, memberID := "", false, int64(9007199254740993)
	for _, tc := range []struct {
		method, path, body string
		call               func(*users.OAService) (*users.OAResponse, error)
	}{
		{"PUT", "/api/v1/user/admins/a%2Fb", `{"company_name":"","first_name":"","last_name":"","website":"","phone_number":"","is_active":false,"password":""}`, func(s *users.OAService) (*users.OAResponse, error) {
			return s.UpdateAdmin("a/b", &users.OAAdminUpdate{OAUserUpdateFields: users.OAUserUpdateFields{
				CompanyName: &empty, FirstName: &empty, LastName: &empty, Website: &empty, PhoneNumber: &empty, IsActive: &disabled,
			}, Password: &empty})
		}},
		{"PUT", "/api/v1/user/admins/a", "{}", func(s *users.OAService) (*users.OAResponse, error) {
			return s.UpdateAdmin("a", &users.OAAdminUpdate{})
		}},
		{"PATCH", "/api/v1/user/vendors/v%3F", `{"is_active":false}`, func(s *users.OAService) (*users.OAResponse, error) {
			return s.SetVendorActive("v?", false)
		}},
		{"PATCH", "/api/v1/user/vendors/v", `{"is_active":true}`, func(s *users.OAService) (*users.OAResponse, error) {
			return s.SetVendorActive("v", true)
		}},
		{"POST", "/api/v1/user/participants/register", `{"origin_r4m_member_id":9007199254740993,"affiliate_user_id":"","email":"","password":""}`, func(s *users.OAService) (*users.OAResponse, error) {
			return s.RegisterParticipant(&users.OAParticipantParams{OAUserParams: users.OAUserParams{Email: &empty, Password: &empty}, AffiliateUserID: &empty, OriginR4MMemberID: &memberID})
		}},
	} {
		const payload = `{"data":{"user_id":"sample"},"unknown":9007199254740993}`
		for _, status := range []int{200, 307, 422} {
			service, fixture := newOAFixture(tc.method, tc.path, tc.body, payload)
			fixture.status = status
			fixture.headers.Set("Location", "https://unused.invalid/")
			result, err := tc.call(service)
			if result == nil || result.StatusCode != status || string(result.Body) != payload || fixture.calls != 1 || !fixture.body.closed ||
				(status == 200 && err != nil) || (status != 200 && !errors.Is(err, route4me.InvalidStatusCode)) {
				t.Fatalf("%s: unexpected result for HTTP %d", tc.path, status)
			}
		}
	}
}

func TestOAAccountRegistrationAndStatusValidation(t *testing.T) {
	service, fixture := newOAFixture(http.MethodPut, "/unused", "{}", "{}")
	check := func(result *users.OAResponse, err error) {
		t.Helper()
		if result != nil || err == nil || fixture.calls != 0 {
			t.Fatal("invalid OA write reached transport")
		}
	}
	for _, id := range []string{"", ".", ".."} {
		check(service.UpdateAdmin(id, &users.OAAdminUpdate{}))
		check(service.SetVendorActive(id, false))
	}
	check(service.UpdateAdmin("a", nil))
	check(service.RegisterParticipant(nil))
	service.Client.APIKey = ""
	check(service.RegisterParticipant(&users.OAParticipantParams{}))
}

func ExampleOAService_UpdateAdmin() {
	name := "Office"
	service, _ := newOAFixture("PUT", "/api/v1/user/admins/a", `{"company_name":"Office"}`, `{"data":{"user_id":"a"}}`)
	printOAUser(service.UpdateAdmin("a", &users.OAAdminUpdate{OAUserUpdateFields: users.OAUserUpdateFields{CompanyName: &name}}))
	// Output: a
}

func ExampleOAService_SetVendorActive() {
	service, _ := newOAFixture("PATCH", "/api/v1/user/vendors/v", `{"is_active":false}`, `{"data":{"user_id":"v"}}`)
	printOAUser(service.SetVendorActive("v", false))
	// Output: v
}

func ExampleOAService_RegisterParticipant() {
	email := "member@example.invalid"
	service, _ := newOAFixture("POST", "/api/v1/user/participants/register", `{"email":"member@example.invalid"}`, `{"data":{"user_id":"p"}}`)
	printOAUser(service.RegisterParticipant(&users.OAParticipantParams{OAUserParams: users.OAUserParams{Email: &email}}))
	// Output: p
}
