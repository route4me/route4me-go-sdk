package addressbook_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/addressbook"
)

const createContactPath = "/api/v5.0/address-book/addresses"

func TestAddressBookCreations(t *testing.T) {
	empty := ""
	for _, op := range []struct {
		path, request, response, field string
		call                           func(*addressbook.V5Service) (map[string]json.RawMessage, error)
	}{
		{createContactPath, `{"address_1":"Example","cached_lat":0,"cached_lng":1.234567890123456789,"optional":null}`, `{"address_id":9007199254740993,"extra":[false,null]}`, "address_id", func(s *addressbook.V5Service) (map[string]json.RawMessage, error) {
			return s.CreateContact(addressbook.V5ContactFields{"address_1": json.RawMessage(`"Example"`), "cached_lat": json.RawMessage("0"), "cached_lng": json.RawMessage("1.234567890123456789"), "optional": nil})
		}},
		{locationTypeTestPath, `{"name":"Depot","description":"","is_parent_type":false,"is_child_type":true}`, `{"root_member_id":9007199254740993,"extra":[false,null]}`, "root_member_id", func(s *addressbook.V5Service) (map[string]json.RawMessage, error) {
			return s.CreateLocationType(&addressbook.LocationTypeCreate{Name: "Depot", Description: &empty, IsChildType: true})
		}},
	} {
		for _, code := range []int{200, 201, 307, 422} {
			service, fixture := newLocationTypeFixture("", "POST", op.path, op.request, op.response)
			fixture.status = code
			result, err := op.call(service)
			if fixture.calls != 1 || fixture.body.closed != 1 {
				t.Fatal("unexpected transport count or response closure")
			}
			if code < 300 {
				if err != nil || string(result[op.field]) != "9007199254740993" || string(result["extra"]) != "[false,null]" {
					t.Fatal("created object lost exact fields")
				}
			} else {
				var httpErr *addressbook.HTTPError
				if result != nil || !errors.Is(err, route4me.InvalidStatusCode) || !errors.As(err, &httpErr) || httpErr.StatusCode != code || string(httpErr.Body) != op.response {
					t.Fatal("unexpected error response")
				}
			}
		}
		for _, body := range []string{"", "null", "[]", "{} {}"} {
			service, fixture := newLocationTypeFixture("", "POST", op.path, op.request, body)
			if result, err := op.call(service); err == nil || result != nil || fixture.body.closed != 1 {
				t.Fatal("invalid created-resource response accepted")
			}
		}
	}
}

func TestAddressBookCreationsValidation(t *testing.T) {
	service, fixture := newLocationTypeFixture("", "POST", "/unused", "", "")
	if got, err := service.CreateContact(nil); got != nil || err == nil {
		t.Fatal("missing contact fields accepted")
	}
	if got, err := service.CreateContact(addressbook.V5ContactFields{"bad": json.RawMessage("{")}); got != nil || err == nil {
		t.Fatal("invalid contact JSON accepted")
	}
	for _, in := range []*addressbook.LocationTypeCreate{nil, {}, {Name: " \t"}} {
		if got, err := service.CreateLocationType(in); got != nil || err == nil {
			t.Fatal("missing location-type name accepted")
		}
	}
	if fixture.calls != 0 {
		t.Fatal("invalid creation reached transport")
	}
}

func ExampleV5Service_CreateContact() {
	const request = `{"address_1":"101 Example St","cached_lat":40.7,"cached_lng":-74.0}`
	service, _ := newLocationTypeFixture("", "POST", createContactPath, request, `{"address_id":101}`)
	result, err := service.CreateContact(addressbook.V5ContactFields{
		"address_1": json.RawMessage(`"101 Example St"`), "cached_lat": json.RawMessage("40.7"), "cached_lng": json.RawMessage("-74.0"),
	})
	if err == nil {
		fmt.Println(string(result["address_id"]))
	}
	// Output: 101
}

func ExampleV5Service_CreateLocationType() {
	const request = `{"name":"Depot","is_parent_type":true,"is_child_type":false}`
	service, _ := newLocationTypeFixture("", "POST", locationTypeTestPath, request, `{"location_type_id":"depot"}`)
	result, err := service.CreateLocationType(&addressbook.LocationTypeCreate{Name: "Depot", IsParentType: true})
	if err == nil {
		fmt.Println(string(result["location_type_id"]))
	}
	// Output: "depot"
}
