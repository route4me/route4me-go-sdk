package addressbook_test

import (
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/addressbook"
)

func TestV5AddressBookDepots(t *testing.T) {
	const response = `[{"address_id":9007199254740993,"nested":{"lat":4.1234567890123456789}},{"address_id":"17"},{"address_id":9007199254740993,"flag":null}]`
	service, fixture := contactListService("depots", response)
	depots, err := service.GetDepots()
	if err != nil || len(depots) != 3 || fixture.calls != 1 {
		t.Fatalf("GetDepots = %v, %v, calls %d", depots, err, fixture.calls)
	}
	if string(depots[0]["address_id"]) != "9007199254740993" || string(depots[1]["address_id"]) != `"17"` ||
		string(depots[2]["address_id"]) != "9007199254740993" || string(depots[2]["flag"]) != "null" ||
		string(depots[0]["nested"]) != `{"lat":4.1234567890123456789}` {
		t.Fatal("depot order or JSON fields changed")
	}
	for _, response := range []string{"[]", "null"} {
		service, _ := contactListService("depots", response)
		depots, err := service.GetDepots()
		if err != nil || len(depots) != 0 || (depots == nil) != (response == "null") {
			t.Fatalf("%s = %v, %v", response, depots, err)
		}
	}
}

func TestV5AddressBookDepotErrors(t *testing.T) {
	for _, response := range []string{`{"results":[]}`, `[42]`, `[{}`, `[] {}`} {
		service, _ := contactListService("depots", response)
		if depots, err := service.GetDepots(); depots != nil || err == nil {
			t.Fatalf("%s returned %v, %v", response, depots, err)
		}
	}
	service, fixture := contactListService("depots", "unavailable")
	fixture.status = http.StatusServiceUnavailable
	depots, err := service.GetDepots()
	var httpErr *addressbook.HTTPError
	if depots != nil || !errors.As(err, &httpErr) || !errors.Is(err, route4me.InvalidStatusCode) ||
		httpErr.StatusCode != http.StatusServiceUnavailable || string(httpErr.Body) != "unavailable" {
		t.Fatalf("HTTP failure returned %v, %v", depots, err)
	}
}

func ExampleV5Service_GetDepots() {
	service, _ := contactListService("depots", `[{"address_id":101,"address_alias":"North Depot"}]`)
	depots, err := service.GetDepots()
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, depot := range depots {
		fmt.Println(string(depot["address_id"]), string(depot["address_alias"]))
	}
	// Output: 101 "North Depot"
}
