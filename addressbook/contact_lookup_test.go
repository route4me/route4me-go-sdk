package addressbook_test

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"testing"

	"github.com/route4me/route4me-go-sdk"
)

func TestLegacyContactByID(t *testing.T) {
	const id = uint64(18446744073709551614)
	const repeated = "18446744073709551614,18446744073709551614"
	for _, tc := range []struct {
		name     string
		response string
		found    bool
		wantErr  bool
	}{
		{"exact match", `{"results":[{"address_id":17},{"address_id":18446744073709551614,"address_alias":"West Depot"}],"total":2}`, true, false},
		{"duplicates", `{"results":[{"address_id":18446744073709551614,"address_alias":"West Depot"},{"address_id":18446744073709551614}],"total":2}`, true, false},
		{"empty", `{"results":[],"total":0}`, false, false},
		{"no match", `{"results":[{"address_id":17}],"total":1}`, false, false},
		{"malformed", `{"results":[`, false, true},
		{"invalid ID", `{"results":[{"address_id":"bad"}]}`, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service, fixture := contactPageService(url.Values{"address_id": {repeated}}, tc.response)
			contact, err := service.GetByID(id)
			if (err != nil) != tc.wantErr || (contact != nil) != tc.found || fixture.calls != 1 {
				t.Fatalf("GetByID = %v, %v, calls %d", contact, err, fixture.calls)
			}
			if tc.found && (contact.ID != id || contact.Alias != "West Depot") {
				t.Fatalf("unexpected contact %+v", contact)
			}
		})
	}

	service, _ := contactPageService(url.Values{}, "")
	failure := errors.New("synthetic transport failure")
	service.Client.Client.Transport = v5DeletionTransport(func(*http.Request) (*http.Response, error) { return nil, failure })
	if contact, err := service.GetByID(17); contact != nil || !errors.Is(err, failure) {
		t.Fatalf("transport failure = %v, %v", contact, err)
	}
	service.Client.Client.Transport = v5DeletionTransport(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusServiceUnavailable, Body: http.NoBody}, nil
	})
	if contact, err := service.GetByID(17); contact != nil || err != route4me.InvalidStatusCode {
		t.Fatalf("HTTP failure = %v, %v", contact, err)
	}
}

func ExampleService_GetByID() {
	service, _ := contactPageService(url.Values{"address_id": {"101,101"}},
		`{"results":[{"address_id":101,"address_alias":"West Depot"}],"total":1}`)
	contact, err := service.GetByID(101)
	if err != nil {
		fmt.Println(err)
		return
	}
	if contact != nil {
		fmt.Println(contact.ID, contact.Alias)
	}
	// Output: 101 West Depot
}
