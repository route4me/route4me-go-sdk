package addressbook_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/route4me/route4me-go-sdk"
)

func TestAddressBookSaveGeocoded(t *testing.T) {
	const path = "/api/address_book/save_geocoded.php"
	for _, id := range []string{"0009007199254740993", "opaque-temporary-id", "temp/\"id\"\\segment\r\né"} {
		encoded, err := json.Marshal(map[string]string{"optimization_problem_id": id})
		if err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct {
			status   int
			response string
			saved    bool
			failed   bool
		}{
			{200, `{"status":true,"future":17}`, true, false}, {200, `{"status":false}`, false, false},
			{200, "{}", false, false}, {200, "{", false, true}, {503, "synthetic failure", false, true},
		} {
			s, calls, body := legacyContactPostFixture("https://example.invalid/custom", path, "", string(encoded), tc.status, tc.response)
			saved, err := s.SaveGeocodedAddresses(id)
			if saved != tc.saved || (err != nil) != tc.failed || *calls != 1 || !body.closed ||
				(tc.status == 503 && !errors.Is(err, route4me.InvalidStatusCode)) {
				t.Fatalf("save acknowledgement = %t, %v; calls %d, closed %v", saved, err, *calls, body.closed)
			}
		}
	}
	s, calls, _ := legacyContactPostFixture("https://example.invalid", path, "", "", 200, "{}")
	if saved, err := s.SaveGeocodedAddresses(""); saved || err == nil || *calls != 0 {
		t.Fatal("empty temporary ID sent a request")
	}
}

func ExampleService_SaveGeocodedAddresses() {
	s, _, _ := legacyContactPostFixture("https://example.invalid", "/api/address_book/save_geocoded.php", "", `{"optimization_problem_id":"temp-42"}`, 200, `{"status":true}`)
	saved, err := s.SaveGeocodedAddresses("temp-42")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("Saved:", saved)
	// Output: Saved: true
}
