package addressbook_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/addressbook"
)

const locationExportTestPath = "/api/v5.0/address-book/locations/export"

var locationExportOperations = []struct {
	name, path, valid string
	input             func(addressbook.LocationListRequest) interface{}
	nilInput          interface{}
	call              func(*addressbook.V5Service, interface{}) error
}{
	{"columns", locationExportTestPath + "/columns", `[]`, func(base addressbook.LocationListRequest) interface{} {
		return &addressbook.LocationExportColumnsRequest{LocationListRequest: base}
	}, (*addressbook.LocationExportColumnsRequest)(nil), func(s *addressbook.V5Service, input interface{}) error {
		_, err := s.GetLocationsExportColumns(input.(*addressbook.LocationExportColumnsRequest))
		return err
	}},
	{"export", locationExportTestPath, `{"status":true}`, func(base addressbook.LocationListRequest) interface{} {
		return &addressbook.LocationExportRequest{LocationListRequest: base}
	}, (*addressbook.LocationExportRequest)(nil), func(s *addressbook.V5Service, input interface{}) error {
		_, err := s.ExportLocations(input.(*addressbook.LocationExportRequest))
		return err
	}},
}

func TestLocationExportsRequests(t *testing.T) {
	for _, operation := range locationExportOperations {
		for _, baseURL := range []string{"", "https://locations.invalid/prefix"} {
			t.Run(operation.name+baseURL, func(t *testing.T) {
				service, fixture := newLocationTypeFixture(baseURL, "POST", operation.path, `{}`, operation.valid)
				client := service.Client.Client
				redirects := 0
				client.CheckRedirect = func(*http.Request, []*http.Request) error { redirects++; return nil }
				policy := reflect.ValueOf(client.CheckRedirect).Pointer()
				if err := operation.call(service, operation.input(addressbook.LocationListRequest{})); err != nil || fixture.calls != 1 || fixture.body.closed != 1 {
					t.Fatalf("location export request failed: %v", err)
				}
				wantTimeout := 11 * time.Second
				if baseURL == "" {
					wantTimeout = route4me.DefaultTimeout
				}
				if service.Client.Client != client || client.Transport != fixture || client.Timeout != wantTimeout || reflect.ValueOf(client.CheckRedirect).Pointer() != policy || redirects != 0 {
					t.Fatal("configured client changed")
				}
			})
		}
		t.Run(operation.name+" inherited fields", func(t *testing.T) {
			filters := addressbook.LocationListFilters{"address_id": json.RawMessage(`[184467440737095516160,0]`), "is_depot": json.RawMessage(`[false]`)}
			zero, empty := int64(0), ""
			sorting := [][]string{{"address_id", "desc"}, {"address_alias", "asc"}}
			fields := []string{"address_id", "address_alias"}
			input := operation.input(addressbook.LocationListRequest{Filters: &filters, SelectedAreas: json.RawMessage(`null`), OrderBy: &sorting, Page: &zero, PerPage: &zero, GroupBy: &empty, SelectedFields: &fields})
			before, err := json.Marshal(input)
			if err != nil {
				t.Fatal(err)
			}
			payload := `{"filters":{"address_id":[184467440737095516160,0],"is_depot":[false]},"selected_areas":null,"order_by":[["address_id","desc"],["address_alias","asc"]],"page":0,"per_page":0,"group_by":"","selected_fields":["address_id","address_alias"]}`
			service, fixture := newLocationTypeFixture("https://locations.invalid", "POST", operation.path, payload, operation.valid)
			if err := operation.call(service, input); err != nil || fixture.calls != 1 || fixture.body.closed != 1 {
				t.Fatalf("shared request fields changed: %v", err)
			}
			after, err := json.Marshal(input)
			if err != nil || string(before) != string(after) {
				t.Fatal("caller request mutated")
			}
		})
	}
	t.Run("columns exact IDs", func(t *testing.T) {
		ids, excluded := []int64{9223372036854775807, 0, 9223372036854775807}, []int64{-9223372036854775808}
		input := &addressbook.LocationExportColumnsRequest{AddressIDs: &ids, ExcludedIDs: &excluded}
		service, fixture := newLocationTypeFixture("https://locations.invalid", "POST", locationExportTestPath+"/columns", `{"address_ids":[9223372036854775807,0,9223372036854775807],"excluded_ids":[-9223372036854775808]}`, `[]`)
		if _, err := service.GetLocationsExportColumns(input); err != nil || fixture.calls != 1 || fixture.body.closed != 1 || len(ids) != 3 || ids[0] != 9223372036854775807 || excluded[0] != -9223372036854775808 {
			t.Fatal("column selection precision, order or ownership changed")
		}
	})
	t.Run("export JSON format", func(t *testing.T) {
		columns, ids, excluded := []string{"address_alias", "address_id", "address_alias"}, []int64{9223372036854775807, 0}, []int64{2}
		filename, format, timezone := "", "csv", ""
		input := &addressbook.LocationExportRequest{Columns: &columns, AddressIDs: &ids, ExcludedIDs: &excluded, Filename: &filename, Format: &format, Timezone: &timezone}
		service, fixture := newLocationTypeFixture("https://locations.invalid", "POST", locationExportTestPath, `{"columns":["address_alias","address_id","address_alias"],"address_ids":[9223372036854775807,0],"excluded_ids":[2],"filename":"","format":"csv","tz":""}`, `{"status":false}`)
		got, err := service.ExportLocations(input)
		if err != nil || got.Status == nil || *got.Status || fixture.calls != 1 || fixture.body.closed != 1 || len(columns) != 3 || columns[0] != "address_alias" || ids[0] != 9223372036854775807 || *input.Format != "csv" {
			t.Fatal("export body, acknowledgment or input changed")
		}
	})
	for _, empty := range []bool{false, true} {
		t.Run(fmt.Sprintf("array presence %t", empty), func(t *testing.T) {
			var ids []int64
			var columns []string
			value := "null"
			if empty {
				ids, columns, value = []int64{}, []string{}, "[]"
			}
			service, fixture := newLocationTypeFixture("https://locations.invalid", "POST", locationExportTestPath+"/columns", `{"address_ids":`+value+`,"excluded_ids":`+value+`}`, `[]`)
			if _, err := service.GetLocationsExportColumns(&addressbook.LocationExportColumnsRequest{AddressIDs: &ids, ExcludedIDs: &ids}); err != nil || fixture.calls != 1 || fixture.body.closed != 1 {
				t.Fatal("column selection array presence changed")
			}
			service, fixture = newLocationTypeFixture("https://locations.invalid", "POST", locationExportTestPath, `{"columns":`+value+`,"address_ids":`+value+`,"excluded_ids":`+value+`}`, `{}`)
			if _, err := service.ExportLocations(&addressbook.LocationExportRequest{Columns: &columns, AddressIDs: &ids, ExcludedIDs: &ids}); err != nil || fixture.calls != 1 || fixture.body.closed != 1 {
				t.Fatal("export array presence changed")
			}
		})
	}
}

func TestLocationExportsResponses(t *testing.T) {
	t.Run("bare columns", func(t *testing.T) {
		body := `[{"field_name":"synthetic_first","field_title":"","group":null,"scope":"synthetic","allowed":false,"future":{"precise":184467440737095516160}},{"field_name":"synthetic_second","allowed":true},{"allowed":null}]`
		service, fixture := newLocationTypeFixture("https://locations.invalid", "POST", locationExportTestPath+"/columns", `{}`, body)
		got, err := service.GetLocationsExportColumns(&addressbook.LocationExportColumnsRequest{})
		if err != nil || got == nil || len(got.Columns) != 3 || *got.Columns[0].FieldName != "synthetic_first" || *got.Columns[1].FieldName != "synthetic_second" || *got.Columns[0].FieldTitle != "" || got.Columns[0].Group != nil || *got.Columns[0].Scope != "synthetic" || got.Columns[0].Allowed == nil || *got.Columns[0].Allowed || !*got.Columns[1].Allowed || got.Columns[2].Allowed != nil || string(got.Raw) != body || fixture.calls != 1 || fixture.body.closed != 1 {
			t.Fatal("column order, fields, allowed presence or raw values changed")
		}
		got.Raw[0] = '{'
		if *got.Columns[0].FieldName != "synthetic_first" {
			t.Fatal("decoded columns alias mutable raw bytes")
		}
	})
	for _, body := range []string{`[]`, `null`} {
		t.Run("columns "+body, func(t *testing.T) {
			service, fixture := newLocationTypeFixture("https://locations.invalid", "POST", locationExportTestPath+"/columns", `{}`, body)
			got, err := service.GetLocationsExportColumns(&addressbook.LocationExportColumnsRequest{})
			if err != nil || got == nil || len(got.Columns) != 0 || (got.Columns != nil) != (body == `[]`) || string(got.Raw) != body || fixture.calls != 1 || fixture.body.closed != 1 {
				t.Fatal("empty/null column response changed")
			}
		})
	}
	for _, tc := range []struct {
		body    string
		present bool
		status  bool
	}{
		{`{}`, false, false},
		{`{"status":null}`, false, false},
		{`{"status":false,"status_code":500,"is_success_status_code":false,"future":{"number":184467440737095516160}}`, true, false},
		{`{"status":true}`, true, true},
	} {
		t.Run("ack "+tc.body, func(t *testing.T) {
			service, fixture := newLocationTypeFixture("https://locations.invalid", "POST", locationExportTestPath, `{}`, tc.body)
			got, err := service.ExportLocations(&addressbook.LocationExportRequest{})
			if err != nil || got == nil || (got.Status != nil) != tc.present || (got.Status != nil && *got.Status != tc.status) || string(got.Raw) != tc.body || fixture.calls != 1 || fixture.body.closed != 1 {
				t.Fatal("acknowledgment inferred from HTTP status or raw data lost")
			}
		})
	}
}

func TestLocationExportsErrors(t *testing.T) {
	for _, operation := range locationExportOperations {
		for _, status := range []int{200, 201, 299, 302, 400, 500} {
			t.Run(fmt.Sprintf("%s/%d", operation.name, status), func(t *testing.T) {
				service, fixture := newLocationTypeFixture("https://locations.invalid", "POST", operation.path, `{}`, operation.valid)
				fixture.status = status
				err := operation.call(service, operation.input(addressbook.LocationListRequest{}))
				if status < 300 {
					if err != nil {
						t.Fatal(err)
					}
				} else {
					var failure *addressbook.HTTPError
					if !errors.As(err, &failure) || !errors.Is(err, route4me.InvalidStatusCode) || failure.StatusCode != status || string(failure.Body) != operation.valid || strings.Contains(err.Error(), operation.valid) {
						t.Fatal("HTTP failure status/body/cause lost")
					}
				}
				if fixture.calls != 1 || fixture.body.closed != 1 {
					t.Fatal("response not closed or follow-up occurred")
				}
			})
		}
		for _, body := range []string{"", "{", "true", `"scalar"`, `{} trailing`, "\u00a0{}"} {
			t.Run(operation.name+" invalid "+body, func(t *testing.T) {
				service, fixture := newLocationTypeFixture("https://locations.invalid", "POST", operation.path, `{}`, body)
				if err := operation.call(service, operation.input(addressbook.LocationListRequest{})); err == nil || fixture.calls != 1 || fixture.body.closed != 1 {
					t.Fatal("invalid success body accepted")
				}
			})
		}
		for _, status := range []int{200, 500} {
			t.Run(fmt.Sprintf("%s/read/%d", operation.name, status), func(t *testing.T) {
				cause := errors.New("synthetic read failure")
				service, fixture := newLocationTypeFixture("https://locations.invalid", "POST", operation.path, `{}`, "")
				fixture.status = status
				fixture.body.Reader = io.MultiReader(strings.NewReader(operation.valid), locationListReadError{cause})
				err := operation.call(service, operation.input(addressbook.LocationListRequest{}))
				if !errors.Is(err, cause) || errors.Is(err, route4me.InvalidStatusCode) || fixture.calls != 1 || fixture.body.closed != 1 {
					t.Fatal("partial read error masked")
				}
			})
		}
		t.Run(operation.name+" timeout", func(t *testing.T) {
			service, fixture := newLocationTypeFixture("https://locations.invalid", "POST", operation.path, `{}`, "")
			fixture.err = context.DeadlineExceeded
			err := operation.call(service, operation.input(addressbook.LocationListRequest{}))
			var timeout interface{ Timeout() bool }
			if !errors.Is(err, context.DeadlineExceeded) || !errors.As(err, &timeout) || !timeout.Timeout() || strings.Contains(err.Error(), "api_key") || strings.Contains(err.Error(), "synthetic +&?key") || fixture.calls != 1 || fixture.body.closed != 0 {
				t.Fatal("timeout cause or safe ordinary error lost")
			}
		})
	}
	t.Run("column envelope rejected", func(t *testing.T) {
		service, fixture := newLocationTypeFixture("https://locations.invalid", "POST", locationExportTestPath+"/columns", `{}`, `{"data":[]}`)
		got, err := service.GetLocationsExportColumns(&addressbook.LocationExportColumnsRequest{})
		var cause *json.UnmarshalTypeError
		if got != nil || !errors.As(err, &cause) || fixture.calls != 1 || fixture.body.closed != 1 {
			t.Fatal("column envelope or decode type accepted incorrectly")
		}
	})
	for _, body := range []string{`null`, `[]`, `{"status":"synthetic-private-value"}`} {
		t.Run("ack shape "+body, func(t *testing.T) {
			service, fixture := newLocationTypeFixture("https://locations.invalid", "POST", locationExportTestPath, `{}`, body)
			got, err := service.ExportLocations(&addressbook.LocationExportRequest{})
			if got != nil || err == nil || strings.Contains(err.Error(), "synthetic-private-value") || fixture.calls != 1 || fixture.body.closed != 1 {
				t.Fatal("invalid acknowledgment accepted or error exposed values")
			}
		})
	}
}

func TestLocationExportsValidation(t *testing.T) {
	for _, operation := range locationExportOperations {
		for _, input := range []interface{}{
			operation.nilInput,
			operation.input(addressbook.LocationListRequest{SelectedAreas: json.RawMessage(`{`)}),
			operation.input(addressbook.LocationListRequest{SelectedAreas: json.RawMessage("\u00a0{}")}),
			operation.input(addressbook.LocationListRequest{Filters: &addressbook.LocationListFilters{"search_query": json.RawMessage(`invalid`)}}),
		} {
			service, fixture := newLocationTypeFixture("https://locations.invalid", "POST", operation.path, `{}`, operation.valid)
			if err := operation.call(service, input); err == nil || fixture.calls != 0 || fixture.body.closed != 0 {
				t.Fatal("invalid input reached transport")
			}
		}
	}
}

func ExampleV5Service_GetLocationsExportColumns() {
	service, fixture := newLocationTypeFixture("https://locations.invalid", "POST", locationExportTestPath+"/columns", `{"filters":{}}`, `[{"field_name":"synthetic_field","field_title":"Synthetic column","allowed":false}]`)
	filters := addressbook.LocationListFilters{}
	result, err := service.GetLocationsExportColumns(&addressbook.LocationExportColumnsRequest{LocationListRequest: addressbook.LocationListRequest{Filters: &filters}})
	if err != nil {
		fmt.Println(err)
		return
	}
	if fixture.calls != 1 || fixture.body.closed != 1 {
		panic("unexpected synthetic request count or closure")
	}
	fmt.Println(*result.Columns[0].FieldName, *result.Columns[0].Allowed)
	// Output: synthetic_field false
}

func ExampleV5Service_ExportLocations() {
	service, fixture := newLocationTypeFixture("https://locations.invalid", "POST", locationExportTestPath, `{"columns":["address_id"],"filename":"synthetic-export","format":"csv","tz":"UTC"}`, `{"status":true}`)
	columns := []string{"address_id"}
	filename, format, timezone := "synthetic-export", "csv", "UTC"
	result, err := service.ExportLocations(&addressbook.LocationExportRequest{Columns: &columns, Filename: &filename, Format: &format, Timezone: &timezone})
	if err != nil {
		fmt.Println(err)
		return
	}
	if fixture.calls != 1 || fixture.body.closed != 1 {
		panic("unexpected synthetic request count or closure")
	}
	fmt.Println("Server status:", *result.Status)
	// Output: Server status: true
}
