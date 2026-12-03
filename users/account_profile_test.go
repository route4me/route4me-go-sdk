package users_test

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/users"
)

const profileEndpoint = "/api/v5.0/profile-api"

func TestV5AccountProfile(t *testing.T) {
	fixture := userReadService(t, "/modules"+profileEndpoint, url.Values{}, http.StatusOK,
		`{"email":"member@example.invalid","member_id":9007199254740993,"root_member_id":"42","preferred_units":"km","api_key":"synthetic"}`)
	service := users.NewV5ServiceWithOptions("example-key", time.Second, "https://example.invalid/modules")
	service.Client.Client.Transport = fixture.Client.Client.Transport
	profile, err := service.GetAccountProfile()
	if err != nil {
		t.Fatal(err)
	}
	if profile.Email != "member@example.invalid" || profile.MemberID.String() != "9007199254740993" || profile.RootMemberID.String() != "42" || profile.PreferredUnits != "km" || profile.APIKey != "synthetic" {
		t.Fatal("incorrect account profile fields")
	}
	for _, tc := range []struct {
		status int
		body   string
	}{
		{http.StatusOK, "{"},
		{http.StatusUnauthorized, "unauthorized"},
	} {
		service.Client = userReadService(t, profileEndpoint, url.Values{}, tc.status, tc.body).Client
		got, err := service.GetAccountProfile()
		if got != nil || err == nil || (tc.status == http.StatusUnauthorized && !errors.Is(err, route4me.InvalidStatusCode)) {
			t.Fatalf("unexpected result for HTTP %d", tc.status)
		}
	}
}

func ExampleV5Service_GetAccountProfile() {
	fixture, closeServer := userReadExample(profileEndpoint, url.Values{},
		`{"member_id":41,"root_member_id":42,"preferred_units":"km"}`)
	defer closeServer()
	service := &users.V5Service{Client: fixture.Client}
	profile, err := service.GetAccountProfile()
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(profile.MemberID, profile.PreferredUnits)
	// Output: 41 km
}

func ExampleV5Service_GetAccountProfile_rootPreferredUnits() {
	// A sub-user and the root account can have different preferences.
	fixture, closeProfile := userReadExample(profileEndpoint, url.Values{},
		`{"member_id":41,"root_member_id":42,"preferred_units":"km"}`)
	defer closeProfile()
	service := &users.V5Service{Client: fixture.Client}
	profile, err := service.GetAccountProfile()
	if err != nil {
		fmt.Println(err)
		return
	}
	rootID, err := profile.RootMemberID.Int64()
	if err != nil {
		fmt.Println(err)
		return
	}
	legacy, closeMember := userReadExample("/api.v4/user.php", url.Values{"member_id": {"42"}},
		`{"member_id":"42","preferred_units":"mi"}`)
	defer closeMember()
	root, err := legacy.GetUserByID(rootID)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(root.PreferredUnits)
	// Output: mi
}
