package users_test

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"testing"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/users"
)

const teamPath = "/api/v5.0/team/users"
const sampleTeamUser = `{"member_id":9007199254740993,"OWNER_MEMBER_ID":"12","member_first_name":"Sam","member_type":"SUB_ACCOUNT_DRIVER","DriverHourlyRate":"12.50","READONLY_USER":false,"can_edit":true,"allowed_submember_types":["SUB_ACCOUNT_DRIVER"],"custom_data":{"region":"west"}} `

func TestUserReadsV5Team(t *testing.T) {
	service := &users.V5Service{Client: userReadService(t, teamPath, url.Values{}, http.StatusOK, "["+sampleTeamUser+",{\"member_id\":2}]").Client}
	members, err := service.ListTeamUsers()
	if err != nil || len(members) != 2 {
		t.Fatalf("list length %d, error %v", len(members), err)
	}
	first := members[0]
	if first.ID.String() != "9007199254740993" || first.OwnerID.String() != "12" || first.Type != users.SubAccountDriver ||
		first.ReadOnly == nil || *first.ReadOnly || first.CanEdit == nil || !*first.CanEdit || first.CanDelete != nil ||
		string(first.DriverHourlyRate) != `"12.50"` || string(first.CustomData) != `{"region":"west"}` ||
		len(first.AllowedSubmemberTypes) != 1 || first.AllowedSubmemberTypes[0] != users.SubAccountDriver || members[1].ID != "2" {
		t.Fatal("team member fields or order changed")
	}
	service.Client = userReadService(t, teamPath, url.Values{}, http.StatusOK, "[]").Client
	if empty, err := service.ListTeamUsers(); err != nil || empty == nil || len(empty) != 0 {
		t.Fatal("empty list did not decode")
	}
	path := teamPath + "/9007199254740993"
	for _, payload := range []string{sampleTeamUser, "[" + sampleTeamUser + "]"} {
		service.Client = userReadService(t, path, url.Values{}, http.StatusOK, payload).Client
		member, err := service.GetTeamUser(9007199254740993)
		if err != nil || member.ID != first.ID || member.FirstName != "Sam" {
			t.Fatal("single member response did not decode")
		}
	}
	for _, payload := range []string{"[]", "[{},{}]", "null", "{}", "{"} {
		service.Client = userReadService(t, path, url.Values{}, http.StatusOK, payload).Client
		if member, err := service.GetTeamUser(9007199254740993); member != nil || err == nil {
			t.Error("expected an invalid lookup response error")
		}
	}
	service.Client = userReadService(t, teamPath, url.Values{}, http.StatusUnauthorized, "").Client
	if got, err := service.ListTeamUsers(); got != nil || !errors.Is(err, route4me.InvalidStatusCode) {
		t.Error("expected list status error")
	}
	service.Client = userReadService(t, path, url.Values{}, http.StatusNotFound, "").Client
	if got, err := service.GetTeamUser(9007199254740993); got != nil || !errors.Is(err, route4me.InvalidStatusCode) {
		t.Error("expected lookup status error")
	}
	service.Client.Client.Transport = userReadTransport(func(*http.Request) (*http.Response, error) {
		t.Fatal("invalid member ID reached transport")
		return nil, nil
	})
	if got, err := service.GetTeamUser(0); got != nil || err == nil {
		t.Error("expected invalid member ID error")
	}
}

func ExampleV5Service_ListTeamUsers() {
	fixture, closeServer := userReadExample(teamPath, url.Values{},
		`[{"member_id":41,"member_first_name":"Sam"},{"member_id":42,"member_first_name":"Lee"}]`)
	defer closeServer()
	service := &users.V5Service{Client: fixture.Client}
	members, err := service.ListTeamUsers()
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, member := range members {
		fmt.Println(member.ID, member.FirstName)
	}
	// Output:
	// 41 Sam
	// 42 Lee
}

func ExampleV5Service_GetTeamUser() {
	fixture, closeServer := userReadExample(teamPath+"/41", url.Values{},
		`{"member_id":41,"member_first_name":"Sam","member_type":"SUB_ACCOUNT_DRIVER"}`)
	defer closeServer()
	service := &users.V5Service{Client: fixture.Client}
	member, err := service.GetTeamUser(41)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(member.FirstName, member.Type)
	// Output: Sam SUB_ACCOUNT_DRIVER
}
