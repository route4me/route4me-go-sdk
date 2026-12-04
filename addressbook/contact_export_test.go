package addressbook_test

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/addressbook"
)

func TestV5AddressBookContactExportRequests(t *testing.T) {
	empty, filename := "", "contacts.csv"
	for _, tc := range []struct {
		data *addressbook.ContactExportRequest
		body string
	}{
		{&addressbook.ContactExportRequest{}, `{}`},
		{&addressbook.ContactExportRequest{IDs: []int64{}}, `{"ids":[]}`},
		{&addressbook.ContactExportRequest{Filename: &empty}, `{"filename":""}`},
		{&addressbook.ContactExportRequest{IDs: []int64{}, Filename: &filename}, `{"ids":[],"filename":"contacts.csv"}`},
	} {
		service, fixture := newAreaExportFixture("export", nil, tc.body)
		result, err := service.Export(tc.data, nil)
		if err != nil || result == nil || fixture.calls != 1 || (tc.data.IDs == nil) != !strings.Contains(tc.body, `"ids"`) {
			t.Fatalf("general export = %+v, %v; calls = %d", result, err, fixture.calls)
		}
	}
	ids := []int64{-9223372036854775808, 9007199254740993, 0, 9223372036854775807, 9007199254740993}
	wantIDs := append([]int64(nil), ids...)
	wantBody := `{"ids":[-9223372036854775808,9007199254740993,0,9223372036854775807,9007199254740993],"filename":"contacts.csv"}`
	service, fixture := newAreaExportFixture("export", nil, wantBody)
	client := service.Client.Client
	result, err := service.ExportByIDs(ids, &filename, nil)
	if err != nil || result == nil || fixture.calls != 1 || !reflect.DeepEqual(ids, wantIDs) || filename != "contacts.csv" {
		t.Fatalf("selected-ID export = %+v, %v", result, err)
	}
	if service.Client.Client != client || client.Transport != fixture || client.Timeout != 37*time.Second || client.CheckRedirect != nil || service.Client.BaseURL != "https://example.invalid/modules" {
		t.Fatal("export changed its configured client")
	}
}

func TestV5AddressBookContactExportOptions(t *testing.T) {
	empty, bodyFilename, queryFilename := "", "body.csv", "query report +&/?.xlsx"
	for _, tc := range []struct {
		bodyFilename *string
		options      *addressbook.ExportOptions
		body         string
		query        url.Values
	}{
		{nil, nil, `{"ids":[17]}`, nil},
		{nil, &addressbook.ExportOptions{}, `{"ids":[17]}`, nil},
		{&empty, &addressbook.ExportOptions{Filename: &empty}, `{"ids":[17],"filename":""}`, url.Values{"filename": {""}}},
		{&bodyFilename, &addressbook.ExportOptions{Filename: &queryFilename}, `{"ids":[17],"filename":"body.csv"}`, url.Values{"filename": {queryFilename}}},
	} {
		service, fixture := newAreaExportFixture("export", tc.query, tc.body)
		result, err := service.ExportByIDs([]int64{17}, tc.bodyFilename, tc.options)
		if err != nil || result == nil || fixture.calls != 1 {
			t.Fatalf("export options = %+v, %v", result, err)
		}
	}
	for _, extension := range []string{"csv", "tsv", "xls", "xlsx"} {
		service, fixture := newAreaExportFixture("export", url.Values{"filename": {queryFilename}, "extension": {extension}}, `{"ids":[17]}`)
		options := &addressbook.ExportOptions{Filename: &queryFilename, Extension: &extension}
		result, err := service.Export(&addressbook.ContactExportRequest{IDs: []int64{17}}, options)
		if err != nil || result == nil || fixture.calls != 1 || *options.Filename != queryFilename || *options.Extension != extension {
			t.Fatalf("export extension = %+v, %v", result, err)
		}
	}
	if empty != "" || bodyFilename != "body.csv" || queryFilename != "query report +&/?.xlsx" {
		t.Fatal("export changed filename values")
	}
}

var contactExportCalls = []struct {
	name string
	call func(*addressbook.V5Service) (*addressbook.ExportResult, error)
}{
	{"general", func(service *addressbook.V5Service) (*addressbook.ExportResult, error) {
		return service.Export(&addressbook.ContactExportRequest{IDs: []int64{17}}, nil)
	}},
	{"selected IDs", func(service *addressbook.V5Service) (*addressbook.ExportResult, error) {
		return service.ExportByIDs([]int64{17}, nil, nil)
	}},
}

func TestV5AddressBookContactExportResponses(t *testing.T) {
	for _, operation := range contactExportCalls {
		for _, status := range []int{200, 202} {
			for _, payload := range []string{"", "opaque acknowledgement", " \n{\"status\":false,\"id\":9007199254740993}\t"} {
				service, fixture := newAreaExportFixture("export", nil, `{"ids":[17]}`)
				fixture.status = status
				fixture.headers = http.Header{"Location": {"https://other.invalid/export/job-1"}, "X-Job-Id": {"job-1"}}
				body := &v5LookupBody{Reader: strings.NewReader(payload)}
				fixture.responseBody = body
				result, err := operation.call(service)
				if err != nil || result == nil || result.StatusCode != status || result.Location != "https://other.invalid/export/job-1" || result.JobID != "job-1" || string(result.Body) != payload || fixture.calls != 1 || !body.closed {
					t.Fatalf("%s response = %+v, %v", operation.name, result, err)
				}
				otherService, otherFixture := newAreaExportFixture("export", nil, `{"ids":[17]}`)
				otherFixture.status, otherFixture.response = status, payload
				again, err := operation.call(otherService)
				if err != nil || again == nil || again.Location != "" || again.JobID != "" || string(again.Body) != payload || otherFixture.calls != 1 {
					t.Fatalf("response without headers = %+v, %v", again, err)
				}
				if len(result.Body) > 0 {
					result.Body[0] = '!'
					if string(again.Body) != payload {
						t.Fatal("export response bodies share mutable storage")
					}
				}
			}
		}
	}
}

func TestV5AddressBookContactExportRedirects(t *testing.T) {
	for _, operation := range contactExportCalls {
		for _, status := range []int{301, 302, 303, 307, 308} {
			service, fixture := newAreaExportFixture("export", nil, `{"ids":[17]}`)
			fixture.status = status
			fixture.headers = http.Header{"Location": {"https://other.invalid/file.csv"}}
			body := &v5LookupBody{Reader: strings.NewReader("redirect acknowledgement")}
			fixture.responseBody = body
			redirectCalls := 0
			failure := errors.New("original redirect policy")
			service.Client.Client.CheckRedirect = func(*http.Request, []*http.Request) error {
				redirectCalls++
				return failure
			}
			client := service.Client.Client
			result, err := operation.call(service)
			var statusError *addressbook.HTTPError
			if result != nil || !errors.As(err, &statusError) || statusError.StatusCode != status || string(statusError.Body) != "redirect acknowledgement" || fixture.calls != 1 || !body.closed || redirectCalls != 0 {
				t.Fatalf("redirect = %+v, %v; calls = %d", result, err, fixture.calls)
			}
			if service.Client.Client != client || client.Timeout != 37*time.Second || client.Transport != fixture || !errors.Is(client.CheckRedirect(nil, nil), failure) || redirectCalls != 1 {
				t.Fatal("export changed the caller's client or redirect policy")
			}
		}
	}
}

func TestV5AddressBookContactExportErrors(t *testing.T) {
	for _, operation := range contactExportCalls {
		for _, status := range []int{201, 204, 400, 404, 406, 500} {
			service, fixture := newAreaExportFixture("export", nil, `{"ids":[17]}`)
			fixture.status = status
			body := &v5LookupBody{Reader: strings.NewReader("synthetic failure")}
			fixture.responseBody = body
			result, err := operation.call(service)
			var statusError *addressbook.HTTPError
			if result != nil || !errors.Is(err, route4me.InvalidStatusCode) || !errors.As(err, &statusError) || statusError.StatusCode != status || string(statusError.Body) != "synthetic failure" || fixture.calls != 1 || !body.closed {
				t.Fatalf("HTTP failure = %+v, %v", result, err)
			}
		}
		for _, status := range []int{200, 202, 500} {
			service, fixture := newAreaExportFixture("export", nil, `{"ids":[17]}`)
			fixture.status = status
			body := &v5LookupBody{Reader: io.MultiReader(strings.NewReader("partial"), v5DeletionBrokenBody{})}
			fixture.responseBody = body
			if result, err := operation.call(service); result != nil || !errors.Is(err, io.ErrUnexpectedEOF) || fixture.calls != 1 || !body.closed {
				t.Fatalf("read failure = %+v, %v", result, err)
			}
		}
		service, fixture := newAreaExportFixture("export", nil, `{"ids":[17]}`)
		failure := errors.New("synthetic export transport failure")
		fixture.transportError = failure
		if result, err := operation.call(service); result != nil || !errors.Is(err, failure) || fixture.calls != 1 {
			t.Fatalf("transport failure = %+v, %v", result, err)
		}
	}
	service, fixture := newAreaExportFixture("export", nil, "")
	if result, err := service.Export(nil, nil); result != nil || err == nil {
		t.Fatal("nil export request was accepted")
	}
	for _, ids := range [][]int64{nil, {}} {
		if result, err := service.ExportByIDs(ids, nil, nil); result != nil || err == nil {
			t.Fatal("empty explicit ID selection was accepted")
		}
	}
	for _, extension := range []string{"", "CSV", "json", "csv&other=1"} {
		options := &addressbook.ExportOptions{Extension: &extension}
		if result, err := service.Export(&addressbook.ContactExportRequest{}, options); result != nil || err == nil {
			t.Fatal("invalid extension was accepted by general export")
		}
		if result, err := service.ExportByIDs([]int64{17}, nil, options); result != nil || err == nil {
			t.Fatal("invalid extension was accepted by selected-ID export")
		}
	}
	if fixture.calls != 0 {
		t.Fatal("invalid export input reached the transport")
	}
}

func ExampleV5Service_Export() {
	filename, extension := "contacts.xlsx", "xlsx"
	service, fixture := newAreaExportFixture("export", url.Values{"filename": {filename}, "extension": {extension}}, `{"ids":[101,102]}`)
	fixture.headers = http.Header{"Location": {"/exports/status/job-1"}}
	result, err := service.Export(&addressbook.ContactExportRequest{IDs: []int64{101, 102}},
		&addressbook.ExportOptions{Filename: &filename, Extension: &extension})
	if err != nil {
		fmt.Println("Export failed:", err)
		return
	}
	// Acceptance is not file completion. The SDK does not poll or download it.
	fmt.Println(result.StatusCode, result.Location)
	// Output: 202 /exports/status/job-1
}

func ExampleV5Service_ExportByIDs() {
	filename := "selected-contacts.csv"
	service, fixture := newAreaExportFixture("export", nil, `{"ids":[101,102],"filename":"selected-contacts.csv"}`)
	fixture.headers = http.Header{"Location": {"/exports/status/job-2"}, "X-Job-Id": {"job-2"}}
	result, err := service.ExportByIDs([]int64{101, 102}, &filename, nil)
	if err != nil {
		fmt.Println("Selected-ID export failed:", err)
		return
	}
	fmt.Println(result.StatusCode, result.JobID, result.Location)
	// Output: 202 job-2 /exports/status/job-2
}
