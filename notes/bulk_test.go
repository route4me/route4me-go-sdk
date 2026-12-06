package notes_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/notes"
)

type bulkOperation struct {
	mutationCase
	invoke func(*notes.Service) (json.RawMessage, error)
}

func bulkOperations() []bulkOperation {
	return []bulkOperation{
		{mutationCase{name: "bulk", method: http.MethodPost, path: "/api/v5.0/notes/bulk-create", payload: `{"notes":[{"route_id":"route","strNoteContents":"synthetic"}]}`}, func(s *notes.Service) (json.RawMessage, error) {
			r, err := s.BulkCreate(&notes.BulkCreateParams{Notes: []notes.BulkNote{{RouteID: "route", Contents: "synthetic"}}})
			if r == nil {
				return nil, err
			}
			return r.Raw, err
		}},
		{mutationCase{name: "type", method: http.MethodPost, path: "/api/v5.0/notes/custom-types", payload: `{"note_custom_type":"condition","note_custom_type_values":["ready"]}`}, func(s *notes.Service) (json.RawMessage, error) {
			r, err := s.CreateCustomType(&notes.CustomTypeParams{Name: "condition", Values: []string{"ready"}})
			if r == nil {
				return nil, err
			}
			return r.Raw, err
		}},
	}
}

func TestV5NotesBulkRequests(t *testing.T) {
	for _, op := range bulkOperations() {
		for _, base := range []string{"", "https://example.invalid/custom"} {
			t.Run(op.name+base, func(t *testing.T) {
				f := mutationFixture(base, op.mutationCase, 200, strings.NewReader(`{}`))
				client, transport := f.service.Client.Client, f.service.Client.Client.Transport
				client.CheckRedirect = func(*http.Request, []*http.Request) error { return nil }
				redirect := reflect.ValueOf(client.CheckRedirect).Pointer()
				raw, err := op.invoke(f.service)
				if err != nil || string(raw) != `{}` || f.calls != 1 || f.body.closed != 1 {
					t.Fatalf("request failed: %v", err)
				}
				timeout := 9 * time.Second
				if base == "" {
					timeout = route4me.DefaultTimeout
				}
				if f.service.Client.Client != client || client.Timeout != timeout || reflect.ValueOf(client.Transport).Pointer() != reflect.ValueOf(transport).Pointer() || reflect.ValueOf(client.CheckRedirect).Pointer() != redirect {
					t.Fatal("configured client changed")
				}
			})
		}
	}
	empty, file, upload := "", "synthetic-file-reference", "synthetic-upload"
	zero, large, coordinate := int64(0), int64(9223372036854775807), float64(0)
	ids, emptyIDs := []int64{large, 0, large}, []int64{}
	input := notes.BulkCreateParams{Notes: []notes.BulkNote{
		{RouteID: "route", Contents: "first \"line\"\n第二", AddressID: &large, DestinationUUID: &empty, UpdateType: &empty, Latitude: &coordinate, Longitude: &coordinate, Speed: &coordinate, Altitude: &coordinate, File: &file, DeviceType: &empty, CustomNoteTypes: &ids, UTCTime: &zero, UploadID: &upload},
		{RouteID: "route", Contents: "second", CustomNoteTypes: &emptyIDs},
		{RouteID: "route", Contents: "second"},
	}, DeviceType: &empty}
	before, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	tc := bulkOperations()[0].mutationCase
	tc.payload = `{"notes":[{"route_id":"route","strNoteContents":"first \"line\"\n第二","address_id":9223372036854775807,"destination_uuid":"","strUpdateType":"","dev_lat":0,"dev_lng":0,"remote_speed":0,"remote_altitude":0,"file":"synthetic-file-reference","device_type":"","custom_note_type":[9223372036854775807,0,9223372036854775807],"utc_time":0,"upload_id":"synthetic-upload"},{"route_id":"route","strNoteContents":"second","custom_note_type":[]},{"route_id":"route","strNoteContents":"second"}],"device_type":""}`
	f := mutationFixture("https://example.invalid/custom", tc, 202, strings.NewReader(`{"status":true,"async":true}`))
	if _, err := f.service.BulkCreate(&input); err != nil || f.calls != 1 || f.body.closed != 1 {
		t.Fatalf("bulk fields failed: %v", err)
	}
	after, _ := json.Marshal(input)
	if string(before) != string(after) || !reflect.DeepEqual(ids, []int64{large, 0, large}) {
		t.Fatal("bulk caller input changed")
	}
	for _, fieldType := range []int{1, 4} {
		custom := notes.CustomTypeParams{Name: " condition ", Values: []string{"ready", "", "ready", "quoted\"\n值"}, FieldType: &fieldType}
		tc = bulkOperations()[1].mutationCase
		tc.payload = fmt.Sprintf(`{"note_custom_type":" condition ","note_custom_type_values":["ready","","ready","quoted\"\n值"],"note_custom_field_type":%d}`, fieldType)
		f = mutationFixture("https://example.invalid", tc, 201, strings.NewReader(`{"data":[]}`))
		before, _ = json.Marshal(custom)
		if _, err := f.service.CreateCustomType(&custom); err != nil || f.calls != 1 || f.body.closed != 1 {
			t.Fatalf("custom type fields failed: %v", err)
		}
		after, _ = json.Marshal(custom)
		if string(before) != string(after) {
			t.Fatal("custom type caller input changed")
		}
	}
}

func TestV5NotesBulkResponses(t *testing.T) {
	for _, value := range []string{"false", "true", "null"} {
		body := `{"status":` + value + `,"async":` + value + `,"unknown":{"exact":1844674407370955161600000}}`
		f := mutationFixture("https://example.invalid", bulkOperations()[0].mutationCase, 202, strings.NewReader(body))
		r, err := f.service.BulkCreate(&notes.BulkCreateParams{Notes: []notes.BulkNote{{RouteID: "route", Contents: "synthetic"}}})
		if err != nil || string(r.Raw) != body || f.body.closed != 1 {
			t.Fatalf("bulk response lost: %v", err)
		}
		if value == "null" {
			if r.Status != nil || r.Async != nil {
				t.Fatal("null flags changed")
			}
		} else if r.Status == nil || r.Async == nil || *r.Status != (value == "true") || *r.Async != (value == "true") {
			t.Fatal("explicit flags changed")
		}
	}
	for _, data := range []string{`[]`, `null`, `[{"note_custom_type_id":"9007199254740993","root_owner_member_id":9223372036854775807,"note_custom_type":"","note_custom_type_values":["ready","","ready"],"note_custom_field_type":4,"extra":true}]`} {
		body := `{"status":false,"code":"9007199254740993","data":` + data + `,"unknown":1844674407370955161600000}`
		f := mutationFixture("https://example.invalid", bulkOperations()[1].mutationCase, 200, strings.NewReader(body))
		r, err := f.service.CreateCustomType(&notes.CustomTypeParams{Name: "condition", Values: []string{"ready"}})
		if err != nil || string(r.Raw) != body || r.Status == nil || *r.Status || r.Code == nil || *r.Code != "9007199254740993" || f.body.closed != 1 {
			t.Fatalf("custom type response lost: %v", err)
		}
		if data == `null` && r.Data != nil || data == `[]` && (r.Data == nil || len(r.Data) != 0) {
			t.Fatal("empty/null definition array changed")
		}
		if len(r.Data) == 1 && (r.Data[0].ID == nil || *r.Data[0].ID != "9007199254740993" || r.Data[0].OwnerMemberID == nil || *r.Data[0].OwnerMemberID != "9223372036854775807" || !reflect.DeepEqual(r.Data[0].Values, []string{"ready", "", "ready"})) {
			t.Fatal("definition precision or order lost")
		}
	}
}

func TestV5NotesBulkErrors(t *testing.T) {
	for _, op := range bulkOperations() {
		for _, status := range []int{201, 202, 299, 302, 307, 400, 503} {
			f := mutationFixture("https://example.invalid", op.mutationCase, status, strings.NewReader(`{"private":"synthetic"}`))
			raw, err := op.invoke(f.service)
			if f.calls != 1 || f.body.closed != 1 {
				t.Fatal("follow-up request or open response")
			}
			if status < 300 {
				if err != nil || string(raw) != `{"private":"synthetic"}` {
					t.Fatalf("successful HTTP status rejected: %v", err)
				}
				continue
			}
			var failure *notes.HTTPError
			if raw != nil || !errors.Is(err, route4me.InvalidStatusCode) || !errors.As(err, &failure) || failure.StatusCode != status || string(failure.Body) != `{"private":"synthetic"}` || strings.Contains(err.Error(), "private") {
				t.Fatal("HTTP error lost or echoed")
			}
		}
		bad := []string{"", `null`, `[]`, `true`, `{`, `{} {}`, `{"status":"private-invalid"}`}
		if op.name == "bulk" {
			bad = append(bad, `{"async":1}`)
		} else {
			bad = append(bad, `{"data":{}}`, `{"code":"private-invalid"}`)
		}
		for _, body := range bad {
			f := mutationFixture("https://example.invalid", op.mutationCase, 200, strings.NewReader(body))
			raw, err := op.invoke(f.service)
			if raw != nil || err == nil || strings.Contains(err.Error(), "private-invalid") || f.calls != 1 || f.body.closed != 1 {
				t.Fatal("invalid response accepted or echoed")
			}
		}
		for _, status := range []int{200, 503} {
			f := mutationFixture("https://example.invalid", op.mutationCase, status, io.MultiReader(strings.NewReader("partial"), failedReader{}))
			raw, err := op.invoke(f.service)
			if raw != nil || !errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, route4me.InvalidStatusCode) || f.calls != 1 || f.body.closed != 1 {
				t.Fatal("read error precedence lost")
			}
		}
		f := mutationFixture("https://example.invalid", op.mutationCase, 200, strings.NewReader(""))
		cause := errors.New("synthetic private cause")
		f.err = cause
		raw, err := op.invoke(f.service)
		var wrapped *url.Error
		if raw != nil || !errors.Is(err, cause) || !errors.As(err, &wrapped) || strings.Contains(err.Error(), "private") || strings.Contains(err.Error(), "api_key") || f.calls != 1 {
			t.Fatal("transport error lost or echoed")
		}
	}
}

func TestV5NotesBulkValidation(t *testing.T) {
	nilIDs, nan := []int64(nil), math.NaN()
	for _, input := range []*notes.BulkCreateParams{nil, {}, {Notes: []notes.BulkNote{}}, {Notes: []notes.BulkNote{{}}}, {Notes: []notes.BulkNote{{RouteID: " ", Contents: "x"}}}, {Notes: []notes.BulkNote{{RouteID: "r", Contents: "x"}, {RouteID: "r", Contents: "\t"}}}, {Notes: []notes.BulkNote{{RouteID: "r", Contents: "x", CustomNoteTypes: &nilIDs}}}, {Notes: []notes.BulkNote{{RouteID: "r", Contents: "x", Latitude: &nan}}}} {
		f := mutationFixture("https://example.invalid", bulkOperations()[0].mutationCase, 200, strings.NewReader(""))
		if r, err := f.service.BulkCreate(input); r != nil || err == nil || f.calls != 0 {
			t.Fatal("invalid bulk input reached transport")
		}
	}
	zero, five := 0, 5
	for _, input := range []*notes.CustomTypeParams{nil, {}, {Name: " ", Values: []string{"x"}}, {Name: "x"}, {Name: "x", Values: []string{}}, {Name: "x", Values: []string{"x"}, FieldType: &zero}, {Name: "x", Values: []string{"x"}, FieldType: &five}} {
		f := mutationFixture("https://example.invalid", bulkOperations()[1].mutationCase, 200, strings.NewReader(""))
		if r, err := f.service.CreateCustomType(input); r != nil || err == nil || f.calls != 0 {
			t.Fatal("invalid custom type reached transport")
		}
	}
}

func ExampleService_BulkCreate() {
	// The fixture configures the public service with a strict in-memory transport.
	// A real caller can use notes.NewService(apiKey) with the same request types.
	tc := bulkOperations()[0].mutationCase
	tc.payload = `{"notes":[{"route_id":"route","strNoteContents":"first"},{"route_id":"route","strNoteContents":"second"}]}`
	f := mutationFixture("https://example.invalid", tc, 202, strings.NewReader(`{"status":true,"async":true}`))
	result, err := f.service.BulkCreate(&notes.BulkCreateParams{Notes: []notes.BulkNote{
		{RouteID: "route", Contents: "first"},
		{RouteID: "route", Contents: "second"},
	}})
	if err != nil {
		fmt.Println("bulk creation failed")
		return
	}
	fmt.Println(*result.Status, *result.Async)
	// Output: true true
}

func ExampleService_CreateCustomType() {
	// This creates a definition on /notes/custom-types, not /custom-note-type.
	f := mutationFixture("https://example.invalid", bulkOperations()[1].mutationCase, 200, strings.NewReader(`{"status":true,"data":[{"note_custom_type_id":7,"note_custom_type":"condition","note_custom_type_values":["ready"]}]}`))
	result, err := f.service.CreateCustomType(&notes.CustomTypeParams{Name: "condition", Values: []string{"ready"}})
	if err != nil {
		fmt.Println("custom type creation failed")
		return
	}
	fmt.Println(*result.Status, *result.Data[0].ID, *result.Data[0].Name)
	// Output: true 7 condition
}
