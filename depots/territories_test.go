package depots_test

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"testing"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/depots"
)

func territoryFixture(page string, status int, payload string) (*depots.JobService, *jobReadFixture) {
	service, fixture := newJobReadFixture("", jobReadCase{prefix: "/depots/territory/api/v1.0/territory/", authenticate: true}, "", []byte(payload))
	fixture.query.Set("page", page)
	fixture.status = status
	return service, fixture
}

func TestDepotJobTerritories(t *testing.T) {
	for _, tc := range []struct {
		page   uint64
		text   string
		status int
	}{
		{0, "0", 200},
		{9007199254740993, "9007199254740993", 200},
		{1, "1", 307},
		{1, "1", 400},
	} {
		service, fixture := territoryFixture(tc.text, tc.status, "opaque")
		response, err := service.GetTerritories(tc.page)
		if response == nil || string(response.Body) != "opaque" || response.StatusCode != tc.status || fixture.calls != 1 || fixture.body.closed != 1 ||
			(tc.status == http.StatusOK && err != nil) || (tc.status != http.StatusOK && !errors.Is(err, route4me.InvalidStatusCode)) {
			t.Fatalf("unexpected response for page %s, status %d", tc.text, tc.status)
		}
	}
	service, fixture := territoryFixture("1", 200, "")
	service.Client.APIKey = ""
	if _, err := service.GetTerritories(1); err == nil || fixture.calls != 0 {
		t.Fatal("missing key reached transport")
	}
	service.Client.APIKey = "example"
	service.Client.BaseURL = "https://%"
	if _, err := service.GetTerritories(1); err == nil || fixture.calls != 0 {
		t.Fatal("invalid custom URL reached transport")
	} else if !errors.As(err, new(url.EscapeError)) {
		t.Fatal("URL error cause was lost")
	}
}

func ExampleJobService_GetTerritories() {
	service, _ := territoryFixture("1", 200, "")
	response, err := service.GetTerritories(1)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(response.StatusCode)
	// Output: 200
}
