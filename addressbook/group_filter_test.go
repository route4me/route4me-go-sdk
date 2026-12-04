package addressbook_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/addressbook"
)

func TestAddressBookSearchGroupFilter(t *testing.T) {
	fields := []string{"address_id", "address_alias", "address_id"}
	zero, limit := uint(0), uint(1)
	query := addressbook.GroupContactSearch{
		Fields: &fields, Offset: &zero, Limit: &limit, AppVersion: "835",
		Filter: map[string]json.RawMessage{"query": json.RawMessage(`"Depot"`), "display": json.RawMessage(`"all"`)},
	}
	const request = `{"fields":["address_id","address_alias","address_id"],"offset":0,"limit":1,"filter":{"display":"all","query":"Depot"}}`
	const response = `{"results":[[9007199254740993,"Depot",9007199254740993]],"total":9007199254740995,"fields":["address_id","address_alias","address_id"],"index_query":"next"}`
	s, calls, body := legacyContactPostFixture("https://example.invalid/custom", "/api.v4/address_book.php", "835", request, 200, response)
	page, err := s.GetContactsByGroupFilter(&query)
	if err != nil || page == nil || *calls != 1 || !body.closed || len(page.Results) != 1 ||
		string(page.Results[0]) != `[9007199254740993,"Depot",9007199254740993]` || page.Total != 9007199254740995 ||
		len(page.Fields) != 3 || page.IndexQuery != "next" || len(fields) != 3 || len(query.Filter) != 2 {
		t.Fatalf("group filter = %+v, %v", page, err)
	}
	empty := []string{}
	query = addressbook.GroupContactSearch{Fields: &empty, Filter: map[string]json.RawMessage{"custom": json.RawMessage(`[false,9007199254740993,null]`)}}
	s, _, _ = legacyContactPostFixture("https://example.invalid", "/api.v4/address_book.php", "", `{"fields":[],"filter":{"custom":[false,9007199254740993,null]}}`, 200, `{"results":[],"total":0}`)
	if page, err := s.GetContactsByGroupFilter(&query); err != nil || page == nil || page.Results == nil || len(page.Results) != 0 {
		t.Fatalf("empty result = %+v, %v", page, err)
	}
}

func TestAddressBookSearchGroupFilterErrors(t *testing.T) {
	query := &addressbook.GroupContactSearch{Filter: map[string]json.RawMessage{"query": json.RawMessage(`""`)}}
	const request = `{"filter":{"query":""}}`
	for _, tc := range []struct {
		status int
		body   string
	}{{200, "null"}, {200, "{"}, {200, "[]"}, {503, "failure"}} {
		s, calls, body := legacyContactPostFixture("https://example.invalid", "/api.v4/address_book.php", "", request, tc.status, tc.body)
		page, err := s.GetContactsByGroupFilter(query)
		if err == nil || page != nil || !body.closed || *calls != 1 || (tc.status == 503 && !errors.Is(err, route4me.InvalidStatusCode)) {
			t.Fatalf("unexpected response for %d: %+v, %v", tc.status, page, err)
		}
	}
	s, calls, _ := legacyContactPostFixture("https://example.invalid", "/api.v4/address_book.php", "", "", 200, "{}")
	for _, input := range []*addressbook.GroupContactSearch{nil, {}, {Filter: map[string]json.RawMessage{"query": json.RawMessage("{")}}} {
		if page, err := s.GetContactsByGroupFilter(input); page != nil || err == nil || *calls != 0 {
			t.Fatal("invalid filter sent a request")
		}
	}
}

func ExampleService_GetContactsByGroupFilter() {
	const request = `{"filter":{"query":"Depot"}}`
	s, _, _ := legacyContactPostFixture("https://example.invalid", "/api.v4/address_book.php", "", request, 200, `{"results":[["Depot"]],"fields":["address_alias"],"total":1}`)
	page, err := s.GetContactsByGroupFilter(&addressbook.GroupContactSearch{
		Filter: map[string]json.RawMessage{"query": json.RawMessage(`"Depot"`)},
	})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(page.Total, string(page.Results[0]))
	// Output: 1 ["Depot"]
}
