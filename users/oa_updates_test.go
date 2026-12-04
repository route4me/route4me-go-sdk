package users_test

import (
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/users"
)

func TestOAAccountUpdateRequests(t *testing.T) {
	empty, active, vendor := "", false, int64(9007199254740993)
	fields := users.OAUserUpdateFields{CompanyName: &empty, IsActive: &active}
	const id = "user/42?#%"
	const escaped = "user%2F42%3F%23%25"
	for _, tc := range []struct {
		path, payload string
		call          func(*users.OAService) (*users.OAResponse, error)
	}{
		{"/api/v1/user/affiliates/" + escaped, `{"company_name":"","is_active":false,"email":"","password":""}`, func(s *users.OAService) (*users.OAResponse, error) {
			return s.UpdateAffiliate(id, &users.OAAffiliateUpdate{OAUserUpdateFields: fields, Email: &empty, Password: &empty})
		}},
		{"/api/v1/user/participants/" + escaped, `{"company_name":"","is_active":false,"affiliate_user_id":""}`, func(s *users.OAService) (*users.OAResponse, error) {
			return s.UpdateParticipant(id, &users.OAParticipantUpdate{OAUserUpdateFields: fields, AffiliateUserID: &empty})
		}},
		{"/api/v1/user/participants/" + escaped + "/telematics-connection/c%2F1", `{"name":""}`, func(s *users.OAService) (*users.OAResponse, error) {
			return s.RenameParticipantConnection(id, "c/1", "")
		}},
		{"/api/v1/user/vendors/" + escaped, `{"vendor_id":9007199254740993}`, func(s *users.OAService) (*users.OAResponse, error) {
			return s.UpdateVendor(id, &users.OAVendorUpdate{VendorID: &vendor})
		}},
	} {
		const payload = `{"data":{"opaque":9007199254740993},"metadata":null}`
		for _, status := range []int{200, 307, 422} {
			service, fixture := newOAFixture(http.MethodPut, tc.path, tc.payload, payload)
			fixture.status = status
			fixture.headers.Set("Location", "https://example.invalid/unused")
			result, err := tc.call(service)
			if result == nil || result.StatusCode != status || string(result.Body) != payload || fixture.calls != 1 || !fixture.body.closed ||
				(status == 200 && err != nil) || (status >= 300 && !errors.Is(err, route4me.InvalidStatusCode)) {
				t.Fatalf("unexpected PUT result for %s, HTTP %d: %v", tc.path, status, err)
			}
		}
	}
}

func TestOAAccountUpdateValidation(t *testing.T) {
	service, fixture := newOAFixture("PUT", "/unused", "{}", "{}")
	expectError := func(result *users.OAResponse, err error) {
		t.Helper()
		if err == nil || result != nil || fixture.calls != 0 {
			t.Fatal("invalid update reached transport or did not return an error")
		}
	}
	for _, id := range []string{"", ".", ".."} {
		expectError(service.UpdateAffiliate(id, &users.OAAffiliateUpdate{}))
		expectError(service.UpdateParticipant(id, &users.OAParticipantUpdate{}))
		expectError(service.UpdateVendor(id, &users.OAVendorUpdate{}))
		expectError(service.RenameParticipantConnection(id, "connection", "name"))
		expectError(service.RenameParticipantConnection("participant", id, "name"))
	}
	expectError(service.UpdateAffiliate("affiliate", nil))
	expectError(service.UpdateParticipant("participant", nil))
	expectError(service.UpdateVendor("vendor", nil))
	service.Client.APIKey = ""
	expectError(service.RenameParticipantConnection("participant", "connection", "name"))
}

func ExampleOAService_UpdateAffiliate() {
	email := "office@example.invalid"
	service, _ := newOAFixture("PUT", "/api/v1/user/affiliates/a1", `{"email":"office@example.invalid"}`, `{"data":{"user_id":"a1"}}`)
	printOAUser(service.UpdateAffiliate("a1", &users.OAAffiliateUpdate{Email: &email}))
	// Output: a1
}

func ExampleOAService_UpdateParticipant() {
	affiliate := "a1"
	service, _ := newOAFixture("PUT", "/api/v1/user/participants/p1", `{"affiliate_user_id":"a1"}`, `{"data":{"user_id":"p1"}}`)
	printOAUser(service.UpdateParticipant("p1", &users.OAParticipantUpdate{AffiliateUserID: &affiliate}))
	// Output: p1
}

func ExampleOAService_RenameParticipantConnection() {
	service, _ := newOAFixture("PUT", "/api/v1/user/participants/p1/telematics-connection/c1", `{"name":"Fleet"}`, `{"data":{"name":"Fleet"}}`)
	result, err := service.RenameParticipantConnection("p1", "c1", "Fleet")
	if err == nil {
		fmt.Println(result.StatusCode)
	}
	// Output: 200
}

func ExampleOAService_UpdateVendor() {
	active := false
	service, _ := newOAFixture("PUT", "/api/v1/user/vendors/v1", `{"is_active":false}`, `{"data":{"user_id":"v1"}}`)
	printOAUser(service.UpdateVendor("v1", &users.OAVendorUpdate{OAUserUpdateFields: users.OAUserUpdateFields{IsActive: &active}}))
	// Output: v1
}
