package addressbook_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"testing"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/addressbook"
)

func TestAddressBookSearchFilters(t *testing.T) {
	zero, limit, end := 0, 5, 12
	query := &addressbook.SearchQuery{
		AddressID: "101,9007199254740993", Query: "North + West & Co.", Fields: "address_id,address_alias",
		Display: "unrouted", Limit: &limit, Offset: &zero, Start: &zero, End: &end,
	}
	wantQuery := url.Values{
		"address_id": {"101,9007199254740993"}, "query": {"North + West & Co."},
		"fields": {"address_id,address_alias"}, "display": {"unrouted"}, "limit": {"5"},
		"offset": {"0"}, "start": {"0"}, "end": {"12"},
	}
	const response = `{"results":[["101",""],{"address_id":9007199254740993,"custom":{"enabled":false,"note":null}}],"total":9007199254740995,"fields":["address_id","address_alias"],"index_query":"query metadata"}`
	service, fixture := contactPageService(wantQuery, response)
	before := *query
	page, err := service.Search(query)
	if err != nil {
		t.Fatal(err)
	}
	wantRows := []json.RawMessage{
		json.RawMessage(`["101",""]`),
		json.RawMessage(`{"address_id":9007199254740993,"custom":{"enabled":false,"note":null}}`),
	}
	if page.Total != 9007199254740995 || page.IndexQuery != "query metadata" ||
		!reflect.DeepEqual(page.Fields, []string{"address_id", "address_alias"}) || !reflect.DeepEqual(page.Results, wantRows) {
		t.Fatalf("search response changed: %+v", page)
	}
	if *query != before || zero != 0 || limit != 5 || end != 12 || fixture.calls != 1 {
		t.Fatal("search changed its arguments or made an extra request")
	}
}

func TestAddressBookSearchEmptyPage(t *testing.T) {
	for _, tc := range []struct {
		name     string
		response string
		nilRows  bool
	}{
		{"empty", `{"results":[],"total":0}`, false},
		{"null", `{"results":null,"total":0}`, true},
		{"omitted", `{"total":0}`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service, fixture := contactPageService(url.Values{}, tc.response)
			page, err := service.Search(nil)
			if err != nil || page == nil || len(page.Results) != 0 || (page.Results == nil) != tc.nilRows || fixture.calls != 1 {
				t.Fatalf("Search(nil) = %+v, %v", page, err)
			}
		})
	}
}

func TestAddressBookSearchErrors(t *testing.T) {
	for _, response := range []string{"", "{", "null", "[]", `{"results":"bad"}`, `{} {}`} {
		service, fixture := contactPageService(url.Values{}, response)
		if page, err := service.Search(&addressbook.SearchQuery{}); err == nil || page != nil || fixture.calls != 1 {
			t.Fatalf("invalid search response = %+v, %v", page, err)
		}
	}
	service, _ := contactPageService(url.Values{}, "")
	service.Client.Client.Transport = v5DeletionTransport(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusServiceUnavailable, Body: http.NoBody}, nil
	})
	if page, err := service.Search(nil); page != nil || err != route4me.InvalidStatusCode {
		t.Fatalf("unexpected HTTP failure: %+v, %v", page, err)
	}
	failure := errors.New("synthetic transport failure")
	service.Client.Client.Transport = v5DeletionTransport(func(*http.Request) (*http.Response, error) { return nil, failure })
	if page, err := service.Search(nil); page != nil || !errors.Is(err, failure) {
		t.Fatalf("unexpected transport failure: %+v, %v", page, err)
	}
}

func ExampleService_Search() {
	limit := 1
	service, _ := contactPageService(url.Values{"fields": {"address_id,address_alias"}, "limit": {"1"}},
		`{"results":[["9007199254740993","East Depot"]],"fields":["address_id","address_alias"],"total":4}`)
	page, err := service.Search(&addressbook.SearchQuery{Fields: "address_id,address_alias", Limit: &limit})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(page.Fields, "of", page.Total)
	for _, row := range page.Results {
		fmt.Println(string(row))
	}
	// Output:
	// [address_id address_alias] of 4
	// ["9007199254740993","East Depot"]
}
