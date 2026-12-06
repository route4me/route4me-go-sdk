package notes_test

import (
	"encoding/json"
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
	"github.com/route4me/route4me-go-sdk/notes"
)

type legacyTypeOperation struct {
	mutationCase
	reply      string
	callLegacy func(*notes.LegacyService) (json.RawMessage, error)
}

func legacyTypeOperations() []legacyTypeOperation {
	return []legacyTypeOperation{
		{mutationCase{name: "list", method: http.MethodGet, path: "/api.v4/note_custom_types.php"}, `[]`, func(s *notes.LegacyService) (json.RawMessage, error) {
			r, err := s.GetCustomTypes()
			if r == nil {
				return nil, err
			}
			return r.Raw, err
		}},
		{mutationCase{name: "create", method: http.MethodPost, path: "/api.v4/note_custom_types.php", payload: `{"type":"condition","values":["ready"]}`}, `{}`, func(s *notes.LegacyService) (json.RawMessage, error) {
			r, err := s.CreateCustomType("condition", []string{"ready"})
			if r == nil {
				return nil, err
			}
			return r.Raw, err
		}},
		{mutationCase{name: "delete", method: http.MethodDelete, path: "/api.v4/note_custom_types.php", payload: `{"id":9223372036854775807}`}, `{}`, func(s *notes.LegacyService) (json.RawMessage, error) {
			r, err := s.DeleteCustomType(9223372036854775807)
			if r == nil {
				return nil, err
			}
			return r.Raw, err
		}},
	}
}

func legacyTypeFixture(base string, tc mutationCase, status int, reader io.Reader) (*notes.LegacyService, *fixture) {
	service := notes.NewLegacyService("synthetic +&? key")
	if base != "" {
		service = notes.NewLegacyServiceWithOptions("synthetic +&? key", 9*time.Second, base)
	}
	// Reuse the strict body/query checker; it cannot delegate to any network.
	f := mutationFixture(service.Client.BaseURL, tc, status, reader)
	service.Client.Client.Transport = f.service.Client.Client.Transport
	return service, f
}

func TestLegacyNoteTypesRequests(t *testing.T) {
	for _, base := range []string{"", "https://example.invalid/custom"} {
		for _, op := range legacyTypeOperations() {
			t.Run(op.name+base, func(t *testing.T) {
				service, f := legacyTypeFixture(base, op.mutationCase, 200, strings.NewReader(op.reply))
				client, transport := service.Client.Client, service.Client.Client.Transport
				client.CheckRedirect = func(*http.Request, []*http.Request) error { return nil }
				redirect := reflect.ValueOf(client.CheckRedirect).Pointer()
				raw, err := op.callLegacy(service)
				if err != nil || string(raw) != op.reply || f.calls != 1 || f.body.closed != 1 {
					t.Fatalf("legacy request failed: %v", err)
				}
				timeout := 9 * time.Second
				if base == "" {
					timeout = route4me.DefaultTimeout
					if service.Client.BaseURL != "https://api.route4me.com" {
						t.Fatal("published legacy host changed")
					}
				}
				if service.Client.Client != client || client.Timeout != timeout || reflect.ValueOf(client.Transport).Pointer() != reflect.ValueOf(transport).Pointer() || reflect.ValueOf(client.CheckRedirect).Pointer() != redirect {
					t.Fatal("caller client changed")
				}
			})
		}
	}
	for _, tc := range []struct {
		name    string
		values  []string
		payload string
	}{
		{"", nil, `{"type":""}`},
		{"", []string{}, `{"type":"","values":[]}`},
		{" condition ", []string{"ready", "", "ready", "quote\"\n值"}, `{"type":" condition ","values":["ready","","ready","quote\"\n值"]}`},
	} {
		request := legacyTypeOperations()[1].mutationCase
		request.payload = tc.payload
		service, f := legacyTypeFixture("https://example.invalid", request, 200, strings.NewReader(`{"result":"synthetic","affected":0}`))
		before, _ := json.Marshal(tc.values)
		if _, err := service.CreateCustomType(tc.name, tc.values); err != nil || f.calls != 1 || f.body.closed != 1 {
			t.Fatalf("creation field preservation failed: %v", err)
		}
		after, _ := json.Marshal(tc.values)
		if string(before) != string(after) {
			t.Fatal("caller values changed")
		}
	}
}

func TestLegacyNoteTypesResponses(t *testing.T) {
	for _, body := range []string{`[]`, `null`, `[{"note_custom_type_id":"9007199254740993","note_custom_type":"","root_owner_member_id":9223372036854775807,"note_custom_type_values":["ready","","ready"],"extra":{"exact":1844674407370955161600000}}]`} {
		service, f := legacyTypeFixture("https://example.invalid", legacyTypeOperations()[0].mutationCase, 200, strings.NewReader(body))
		r, err := service.GetCustomTypes()
		if err != nil || string(r.Raw) != body || f.calls != 1 || f.body.closed != 1 {
			t.Fatalf("legacy list response lost: %v", err)
		}
		if body == `null` && r.Data != nil || body == `[]` && (r.Data == nil || len(r.Data) != 0) {
			t.Fatal("empty/null list changed")
		}
		if len(r.Data) == 1 && (r.Data[0].ID == nil || *r.Data[0].ID != "9007199254740993" || r.Data[0].OwnerMemberID == nil || *r.Data[0].OwnerMemberID != "9223372036854775807" || r.Data[0].Name == nil || *r.Data[0].Name != "" || !reflect.DeepEqual(r.Data[0].Values, []string{"ready", "", "ready"})) {
			t.Fatal("legacy definition precision, presence or order changed")
		}
	}
	for _, op := range legacyTypeOperations()[1:] {
		for _, body := range []string{`{}`, `{"result":null,"affected":null}`, `{"result":"","affected":0}`, `{"result":"error","affected":"9007199254740993","unknown":1844674407370955161600000}`} {
			service, f := legacyTypeFixture("https://example.invalid", op.mutationCase, 200, strings.NewReader(body))
			var r *notes.LegacyCustomTypeResult
			var err error
			if op.name == "create" {
				r, err = service.CreateCustomType("condition", []string{"ready"})
			} else {
				r, err = service.DeleteCustomType(9223372036854775807)
			}
			if err != nil || string(r.Raw) != body || f.calls != 1 || f.body.closed != 1 {
				t.Fatalf("legacy acknowledgment lost: %v", err)
			}
			if body == `{}` || strings.Contains(body, `"result":null`) {
				if r.Result != nil || r.Affected != nil {
					t.Fatal("omitted/null acknowledgment changed")
				}
			} else if strings.Contains(body, `"affected":0`) {
				if r.Result == nil || *r.Result != "" || r.Affected == nil || *r.Affected != "0" {
					t.Fatal("empty/zero acknowledgment changed")
				}
			} else if r.Result == nil || *r.Result != "error" || r.Affected == nil || *r.Affected != "9007199254740993" {
				t.Fatal("server result or exact count was reinterpreted")
			}
		}
	}
}

func TestLegacyNoteTypesErrors(t *testing.T) {
	for _, op := range legacyTypeOperations() {
		for _, status := range []int{201, 202, 204, 302, 303, 307, 400, 503} {
			service, f := legacyTypeFixture("https://example.invalid", op.mutationCase, status, strings.NewReader(`{"private":"synthetic"}`))
			raw, err := op.callLegacy(service)
			var failure *notes.HTTPError
			if raw != nil || !errors.Is(err, route4me.InvalidStatusCode) || !errors.As(err, &failure) || failure.StatusCode != status || string(failure.Body) != `{"private":"synthetic"}` || strings.Contains(err.Error(), "private") || f.calls != 1 || f.body.closed != 1 {
				t.Fatal("legacy HTTP error lost, echoed or followed")
			}
		}
		bad := []string{"", `{`, `true`, `[] []`}
		if op.name == "list" {
			bad = append(bad, `{}`, `[{"note_custom_type_id":"private-invalid"}]`, `[{"note_custom_type_values":{}}]`)
		} else {
			bad = append(bad, `null`, `[]`, `{"result":false}`, `{"affected":"private-invalid"}`)
		}
		for _, body := range bad {
			service, f := legacyTypeFixture("https://example.invalid", op.mutationCase, 200, strings.NewReader(body))
			raw, err := op.callLegacy(service)
			if raw != nil || err == nil || strings.Contains(err.Error(), "private-invalid") || f.calls != 1 || f.body.closed != 1 {
				t.Fatal("invalid legacy response accepted or echoed")
			}
		}
		for _, status := range []int{200, 503} {
			service, f := legacyTypeFixture("https://example.invalid", op.mutationCase, status, io.MultiReader(strings.NewReader("partial"), failedReader{}))
			raw, err := op.callLegacy(service)
			if raw != nil || !errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, route4me.InvalidStatusCode) || f.calls != 1 || f.body.closed != 1 {
				t.Fatal("legacy read error precedence changed")
			}
		}
		service, f := legacyTypeFixture("https://example.invalid", op.mutationCase, 200, strings.NewReader(""))
		cause := errors.New("synthetic private cause")
		f.err = cause
		raw, err := op.callLegacy(service)
		var wrapped *url.Error
		if raw != nil || !errors.Is(err, cause) || !errors.As(err, &wrapped) || strings.Contains(err.Error(), "private") || strings.Contains(err.Error(), "api_key") || f.calls != 1 {
			t.Fatal("legacy transport error lost or echoed")
		}
	}
}

func TestLegacyNoteTypesValidation(t *testing.T) {
	for _, id := range []int64{0, -1, -9223372036854775808} {
		service, f := legacyTypeFixture("https://example.invalid", legacyTypeOperations()[2].mutationCase, 200, strings.NewReader(""))
		if r, err := service.DeleteCustomType(id); r != nil || err == nil || f.calls != 0 {
			t.Fatal("invalid legacy deletion reached transport")
		}
	}
}

func ExampleLegacyService_GetCustomTypes() {
	// The fixture uses NewLegacyService with a strict in-memory transport.
	service, _ := legacyTypeFixture("", legacyTypeOperations()[0].mutationCase, 200, strings.NewReader(`[{"note_custom_type_id":7,"note_custom_type":"condition","note_custom_type_values":["ready"]}]`))
	result, err := service.GetCustomTypes()
	if err != nil {
		fmt.Println("listing failed")
		return
	}
	fmt.Println(*result.Data[0].ID, *result.Data[0].Name)
	// Output: 7 condition
}

func ExampleLegacyService_CreateCustomType() {
	service, _ := legacyTypeFixture("", legacyTypeOperations()[1].mutationCase, 200, strings.NewReader(`{"result":"success","affected":1}`))
	result, err := service.CreateCustomType("condition", []string{"ready"})
	if err != nil {
		fmt.Println("creation failed")
		return
	}
	fmt.Println(*result.Result, *result.Affected)
	// Output: success 1
}

func ExampleLegacyService_DeleteCustomType() {
	tc := legacyTypeOperations()[2].mutationCase
	tc.payload = `{"id":7}`
	service, _ := legacyTypeFixture("", tc, 200, strings.NewReader(`{"result":"success","affected":1}`))
	result, err := service.DeleteCustomType(7)
	if err != nil {
		fmt.Println("deletion failed")
		return
	}
	fmt.Println(*result.Result, *result.Affected)
	// Output: success 1
}
