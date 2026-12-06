package users_test

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/route4me/route4me-go-sdk"
)

func TestMemberCustomData(t *testing.T) {
	const id = 9007199254740993
	const inputJSON = `{"custom_data":{"":"","special & 雪":"a+b"}}`
	fields := map[string]string{"": "", "special & 雪": "a+b"}
	service, fixture := newMemberEditFixture("/api.v4/user.php", inputJSON, `{"member_id":"9007199254740993","custom_data":{"saved":"yes"}}`)
	fixture.query.Set("member_id", "9007199254740993")
	got, err := service.UpdateMemberCustomData(id, fields)
	if err != nil || !reflect.DeepEqual(got, map[string]string{"saved": "yes"}) ||
		!reflect.DeepEqual(fields, map[string]string{"": "", "special & 雪": "a+b"}) || fixture.calls != 1 || !fixture.body.closed {
		t.Fatal("unexpected member update request or result")
	}
	service, fixture = newMemberEditFixture("/api.v4/user.php", `{"custom_data":{}}`, `{"custom_data":{}}`)
	fixture.query.Set("member_id", "17")
	got, err = service.UpdateMemberCustomData(17, map[string]string{})
	if err != nil || got == nil || len(got) != 0 {
		t.Fatal("empty custom data did not round-trip")
	}
}

func TestMemberCustomDataErrors(t *testing.T) {
	for _, tc := range []struct {
		status int
		body   string
	}{
		{http.StatusOK, "null"},
		{http.StatusOK, `{"custom_data":`},
		{http.StatusOK, `{"custom_data":["invalid"]}`},
		{http.StatusTemporaryRedirect, "redirect"},
		{http.StatusBadRequest, "bad request"},
	} {
		service, fixture := newMemberEditFixture("/api.v4/user.php", `{"custom_data":{}}`, tc.body)
		fixture.query.Set("member_id", "17")
		fixture.status = tc.status
		fixture.headers = http.Header{"Location": {"https://unused.invalid"}}
		got, err := service.UpdateMemberCustomData(17, map[string]string{})
		if got != nil || err == nil || (tc.status != http.StatusOK && !errors.Is(err, route4me.InvalidStatusCode)) ||
			fixture.calls != 1 || !fixture.body.closed {
			t.Fatalf("unexpected outcome for status %d", tc.status)
		}
	}

	service, fixture := newMemberEditFixture("/api.v4/user.php", `{"custom_data":{}}`, "")
	fixture.query.Set("member_id", "17")
	fixture.body.Reader = io.MultiReader(strings.NewReader("{"), appLicenseReadError{})
	if _, err := service.UpdateMemberCustomData(17, map[string]string{}); !errors.Is(err, io.ErrUnexpectedEOF) || !fixture.body.closed {
		t.Fatal("partial response was not reported")
	}
	service, fixture = newMemberEditFixture("/api.v4/user.php", "", "")
	if _, err := service.UpdateMemberCustomData(0, map[string]string{}); err == nil {
		t.Fatal("accepted missing member ID")
	}
	if _, err := service.UpdateMemberCustomData(17, nil); err == nil || fixture.calls != 0 {
		t.Fatal("invalid inputs reached transport")
	}
}

func ExampleService_UpdateMemberCustomData() {
	service, fixture := newMemberEditFixture("/api.v4/user.php", `{"custom_data":{"region":"north"}}`, `{"member_id":"17","custom_data":{"region":"north"}}`)
	fixture.query.Set("member_id", "17")

	saved, err := service.UpdateMemberCustomData(17, map[string]string{"region": "north"})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(saved["region"])
	// Output: north
}
