package addressbook_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/route4me/route4me-go-sdk/addressbook"
)

func TestV5AddressBookBatchContacts(t *testing.T) {
	contacts := []addressbook.V5ContactFields{
		{"address_1": json.RawMessage(`"A"`), "cached_lat": json.RawMessage("0"), "cached_lng": json.RawMessage("2.34567890123456789")},
		{"address_1": json.RawMessage(`"B"`), "cached_lat": json.RawMessage("0"), "cached_lng": json.RawMessage("0")},
	}
	fields := addressbook.V5ContactFields{"custom": json.RawMessage(`{"flag":false,"note":null}`), "address_2": json.RawMessage(`""`)}
	ids := []int64{9007199254740993, 27, 9007199254740993}
	for _, tc := range []struct {
		name, method, suffix, payload string
		call                          func(*addressbook.V5Service) (*addressbook.BatchContactResult, error)
	}{
		{"create", http.MethodPost, "batch-create", `{"data":[{"address_1":"A","cached_lat":0,"cached_lng":2.34567890123456789},{"address_1":"B","cached_lat":0,"cached_lng":0}]}`,
			func(s *addressbook.V5Service) (*addressbook.BatchContactResult, error) {
				return s.BatchCreate(contacts)
			}},
		{"update", http.MethodPut, "batch-update", `{"address_2":"","address_ids":[9007199254740993,27,9007199254740993],"custom":{"flag":false,"note":null}}`,
			func(s *addressbook.V5Service) (*addressbook.BatchContactResult, error) {
				return s.BatchUpdateByIDs(ids, fields)
			}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const records = `[{"address_id":9007199254740993,"extra":[null]},{"address_id":27}]`
			for _, reply := range []string{records, `{"results":` + records + "}"} {
				service, calls, body := v5ContactWriteFixture(tc.method, tc.suffix, tc.payload, 200, reply)
				result, err := tc.call(service)
				if err != nil || result == nil || result.Status != nil || len(result.Results) != 2 || *calls != 1 || !body.closed {
					t.Fatalf("batch = %+v, %v, calls %d", result, err, *calls)
				}
				if string(result.Results[0]["address_id"]) != "9007199254740993" || string(result.Results[1]["address_id"]) != "27" ||
					string(result.Results[0]["extra"]) != "[null]" {
					t.Fatal("batch results changed order or field values")
				}
			}
			service, _, _ := v5ContactWriteFixture(tc.method, tc.suffix, tc.payload, 200, `{"status":false}`)
			result, err := tc.call(service)
			if err != nil || result == nil || result.Status == nil || *result.Status || result.Results != nil {
				t.Fatalf("status acknowledgement = %+v, %v", result, err)
			}
			service, _, _ = v5ContactWriteFixture(tc.method, tc.suffix, tc.payload, 200, `{"results":[]}`)
			if result, err := tc.call(service); err != nil || result == nil || result.Results == nil || len(result.Results) != 0 {
				t.Fatalf("empty batch result = %+v, %v", result, err)
			}
			service, _, _ = v5ContactWriteFixture(tc.method, tc.suffix, tc.payload, 406, "example rejection")
			result, err = tc.call(service)
			var httpErr *addressbook.HTTPError
			if result != nil || !errors.As(err, &httpErr) || httpErr.StatusCode != 406 || string(httpErr.Body) != "example rejection" {
				t.Fatalf("batch HTTP error = %+v, %v", result, err)
			}
		})
	}
	if _, added := fields["address_ids"]; added || len(fields) != 2 || ids[1] != 27 {
		t.Fatal("batch update mutated caller-owned input")
	}
}

func TestV5AddressBookBatchErrors(t *testing.T) {
	for _, reply := range []string{"", `{}`, `null`, `{"results":"invalid"}`, `[17]`, `[] {}`} {
		service, _, _ := v5ContactWriteFixture("PUT", "batch-update", `{"address_ids":[17],"eligible_depot":false}`, 200, reply)
		if result, err := service.BatchUpdateByIDs([]int64{17}, addressbook.V5ContactFields{"eligible_depot": json.RawMessage("false")}); result != nil || err == nil {
			t.Fatalf("invalid response: %+v, %v", result, err)
		}
	}
	service, calls, _ := v5ContactWriteFixture("POST", "batch-create", "", 200, "")
	for _, contacts := range [][]addressbook.V5ContactFields{nil, {}, {nil}, {{"bad": json.RawMessage("{")}}} {
		if result, err := service.BatchCreate(contacts); result != nil || err == nil {
			t.Fatal("invalid batch create accepted")
		}
	}
	for _, fields := range []addressbook.V5ContactFields{nil, {}, {"address_ids": json.RawMessage("[19]")}, {"bad": json.RawMessage("{")}} {
		if result, err := service.BatchUpdateByIDs([]int64{17}, fields); result != nil || err == nil {
			t.Fatal("invalid batch update accepted")
		}
	}
	if result, err := service.BatchUpdateByIDs(nil, addressbook.V5ContactFields{"address_alias": json.RawMessage(`"A"`)}); result != nil || err == nil || *calls != 0 {
		t.Fatal("invalid batch sent a request")
	}
}

func ExampleV5Service_BatchCreate() {
	service, _, _ := v5ContactWriteFixture("POST", "batch-create", `{"data":[{"address_1":"Example Street","cached_lat":0,"cached_lng":0}]}`, 200,
		`{"results":[{"address_id":17}]}`)
	result, err := service.BatchCreate([]addressbook.V5ContactFields{{
		"address_1": json.RawMessage(`"Example Street"`), "cached_lat": json.RawMessage("0"), "cached_lng": json.RawMessage("0"),
	}})
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, contact := range result.Results {
		fmt.Println("Created", string(contact["address_id"]))
	}
	// Output: Created 17
}

func ExampleV5Service_BatchUpdateByIDs() {
	service, _, _ := v5ContactWriteFixture("PUT", "batch-update", `{"address_ids":[17,19],"eligible_depot":false}`, 200,
		`[{"address_id":17},{"address_id":19}]`)
	result, err := service.BatchUpdateByIDs([]int64{17, 19}, addressbook.V5ContactFields{"eligible_depot": json.RawMessage("false")})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("Returned contacts:", len(result.Results))
	// Output: Returned contacts: 2
}
