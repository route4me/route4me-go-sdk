package notes_test

import (
	"context"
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

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type responseBody struct {
	io.Reader
	closed int
}

func (body *responseBody) Close() error { body.closed++; return nil }

type result struct {
	note  *notes.NoteResult
	page  *notes.Page
	types *notes.CustomTypesResult
}

func (r result) raw() string {
	if r.note != nil {
		return string(r.note.Raw)
	}
	if r.page != nil {
		return string(r.page.Raw)
	}
	if r.types != nil {
		return string(r.types.Raw)
	}
	return ""
}

type operation struct {
	name, path string
	query      url.Values
	call       func(*notes.Service) (result, error)
}

func operations() []operation {
	return []operation{
		{"note", "/api/v5.0/notes/note", nil, func(s *notes.Service) (result, error) { r, e := s.Get("note"); return result{note: r}, e }},
		{"route", "/api/v5.0/notes/route/route", nil, func(s *notes.Service) (result, error) { r, e := s.GetByRoute("route", nil); return result{page: r}, e }},
		{"destination", "/api/v5.0/notes/destination/9007199254740993", nil, func(s *notes.Service) (result, error) {
			r, e := s.GetByDestination("9007199254740993", nil)
			return result{page: r}, e
		}},
		{"types", "/api/v5.0/notes/custom-types", nil, func(s *notes.Service) (result, error) { r, e := s.GetCustomTypes(); return result{types: r}, e }},
	}
}

type fixture struct {
	service *notes.Service
	calls   int
	body    *responseBody
	err     error
}

// The transport accepts one exact synthetic request and never uses a network.
func newFixture(baseURL string, op operation, status int, body io.Reader) *fixture {
	const key = "synthetic +&? key"
	f := &fixture{body: &responseBody{Reader: body}}
	if baseURL == "" {
		f.service = notes.NewService(key)
		baseURL = notes.BaseURL
	} else {
		f.service = notes.NewServiceWithOptions(key, 9*time.Second, baseURL)
	}
	base, err := url.Parse(baseURL)
	if err != nil {
		panic(err)
	}
	query := url.Values{"api_key": {key}}
	for name, values := range op.query {
		query[name] = append([]string(nil), values...)
	}
	f.service.Client.Client.Transport = transportFunc(func(request *http.Request) (*http.Response, error) {
		f.calls++
		if f.calls != 1 || request.Method != http.MethodGet || request.Body != nil || request.ContentLength != 0 ||
			request.URL.Scheme != base.Scheme || request.URL.Host != base.Host || request.URL.EscapedPath() != base.EscapedPath()+op.path ||
			!reflect.DeepEqual(request.URL.Query(), query) || request.URL.RawQuery != query.Encode() ||
			request.Header.Get("Accept") != "application/json" || request.Header.Get("Content-Type") != "" || request.Header.Get("Authorization") != "" {
			return nil, errors.New("unexpected note request")
		}
		if f.err != nil {
			return nil, f.err
		}
		return &http.Response{StatusCode: status, Body: f.body, Header: http.Header{"Location": {"https://example.invalid/not-followed"}}, Request: request}, nil
	})
	return f
}

func TestV5NotesRequests(t *testing.T) {
	one, large := int64(1), int64(9223372036854775807)
	options := notes.PageOptions{Page: &large, PerPage: &one}
	id := "opaque /?#%+"
	escaped := "opaque%20%2F%3F%23%25+"
	cases := append(operations(), []operation{
		{"note-escaped", "/api/v5.0/notes/" + escaped, nil, func(s *notes.Service) (result, error) { r, e := s.Get(id); return result{note: r}, e }},
		{"note-zero-id", "/api/v5.0/notes/0", nil, func(s *notes.Service) (result, error) { r, e := s.Get("0"); return result{note: r}, e }},
		{"route-page", "/api/v5.0/notes/route/" + escaped, url.Values{"page": {"9223372036854775807"}, "per_page": {"1"}}, func(s *notes.Service) (result, error) { r, e := s.GetByRoute(id, &options); return result{page: r}, e }},
		{"destination-page", "/api/v5.0/notes/destination/" + escaped, url.Values{"page": {"9223372036854775807"}, "per_page": {"1"}}, func(s *notes.Service) (result, error) {
			r, e := s.GetByDestination(id, &options)
			return result{page: r}, e
		}},
		{"page-only", "/api/v5.0/notes/route/route", url.Values{"page": {"1"}}, func(s *notes.Service) (result, error) {
			r, e := s.GetByRoute("route", &notes.PageOptions{Page: &one})
			return result{page: r}, e
		}},
		{"size-only", "/api/v5.0/notes/destination/0", url.Values{"per_page": {"1"}}, func(s *notes.Service) (result, error) {
			r, e := s.GetByDestination("0", &notes.PageOptions{PerPage: &one})
			return result{page: r}, e
		}},
		{"empty-options", "/api/v5.0/notes/route/route", nil, func(s *notes.Service) (result, error) {
			r, e := s.GetByRoute("route", &notes.PageOptions{})
			return result{page: r}, e
		}},
	}...)
	for _, baseURL := range []string{"", "https://example.invalid/custom"} {
		for _, op := range cases {
			t.Run(op.name+baseURL, func(t *testing.T) {
				f := newFixture(baseURL, op, 200, strings.NewReader(`{"future":{"exact":1844674407370955161600000}}`))
				client, transport := f.service.Client.Client, f.service.Client.Client.Transport
				client.CheckRedirect = func(*http.Request, []*http.Request) error { return nil }
				redirect := reflect.ValueOf(client.CheckRedirect).Pointer()
				r, err := op.call(f.service)
				if err != nil || r.raw() != `{"future":{"exact":1844674407370955161600000}}` || f.calls != 1 || f.body.closed != 1 {
					t.Fatalf("request failed: %v", err)
				}
				timeout := 9 * time.Second
				if baseURL == "" {
					timeout = route4me.DefaultTimeout
				}
				if f.service.Client.Client != client || client.Timeout != timeout || reflect.ValueOf(client.Transport).Pointer() != reflect.ValueOf(transport).Pointer() || reflect.ValueOf(client.CheckRedirect).Pointer() != redirect {
					t.Fatal("configured client changed")
				}
			})
		}
	}
	if one != 1 || large != 9223372036854775807 || options.Page != &large || options.PerPage != &one {
		t.Fatal("caller options changed")
	}
}

func TestV5NotesResponses(t *testing.T) {
	const noteJSON = `{"note_id":9007199254740993,"note_uuid":"","upload_id":null,"route_id":"route","route_destination_id":"1844674407370955161600000","destination_uuid":"destination","ts_added":"opaque-time","activity_type":"synthetic","upload_extension":"txt","upload_url":"https://example.invalid/never-fetch","upload_type":"text","contents":"","lat":0,"lng":"-0.25","device_type":"synthetic","custom_types":[{"note_custom_entry_id":"entry","note_id":9007199254740993,"note_uuid":"note","note_custom_type_id":9007199254740995,"note_custom_value":"","note_custom_type":"synthetic","unknown":false}],"unknown":{"exact":1844674407370955161600000}}`
	f := newFixture("https://example.invalid", operations()[0], 200, strings.NewReader(noteJSON))
	note, err := f.service.Get("note")
	if err != nil || note == nil || string(note.Raw) != noteJSON || note.ID == nil || *note.ID != "9007199254740993" || note.RouteDestinationID == nil || *note.RouteDestinationID != "1844674407370955161600000" || note.UUID == nil || *note.UUID != "" || note.UploadID != nil || note.AddedAt == nil || *note.AddedAt != "opaque-time" || note.Contents == nil || *note.Contents != "" || note.Latitude == nil || *note.Latitude != "0" || note.Longitude == nil || *note.Longitude != "-0.25" || len(note.CustomTypes) != 1 || note.CustomTypes[0].TypeID == nil || *note.CustomTypes[0].TypeID != "9007199254740995" || f.calls != 1 || f.body.closed != 1 {
		t.Fatalf("note fields changed: %v", err)
	}
	for _, op := range operations()[1:3] {
		data := `{"data":[` + noteJSON + `,{"note_id":2}],"total":"1844674407370955161600000","current_page":0,"last_page":null,"per_page":1,"next_page_url":"https://example.invalid/never-follow"}`
		f := newFixture("https://example.invalid", op, 200, strings.NewReader(data))
		r, err := op.call(f.service)
		if err != nil || r.page == nil || len(r.page.Data) != 2 || r.page.Data[0].ID == nil || *r.page.Data[0].ID != "9007199254740993" || r.page.Data[1].ID == nil || *r.page.Data[1].ID != "2" || r.page.Total == nil || *r.page.Total != "1844674407370955161600000" || r.page.CurrentPage == nil || *r.page.CurrentPage != "0" || r.page.LastPage != nil || r.page.PerPage == nil || *r.page.PerPage != "1" || r.raw() != data || f.calls != 1 || f.body.closed != 1 {
			t.Fatalf("note page changed: %v", err)
		}
	}
	const typesJSON = `{"status":false,"code":0,"data":[{"note_custom_type_id":9007199254740993,"note_custom_type":"synthetic","root_owner_member_id":"1844674407370955161600000","note_custom_type_values":["last","","last"],"note_custom_field_type":0}],"extra":{"value":null}}`
	f = newFixture("https://example.invalid", operations()[3], 200, strings.NewReader(typesJSON))
	types, err := f.service.GetCustomTypes()
	if err != nil || types == nil || types.Status == nil || *types.Status || types.Code == nil || *types.Code != "0" || len(types.Data) != 1 || types.Data[0].ID == nil || *types.Data[0].ID != "9007199254740993" || types.Data[0].OwnerMemberID == nil || *types.Data[0].OwnerMemberID != "1844674407370955161600000" || types.Data[0].FieldType == nil || *types.Data[0].FieldType != "0" || !reflect.DeepEqual(types.Data[0].Values, []string{"last", "", "last"}) || string(types.Raw) != typesJSON || f.calls != 1 || f.body.closed != 1 {
		t.Fatalf("custom types changed: %v", err)
	}
	for _, op := range operations() {
		for _, data := range []string{`{}`, `{"data":[]}`, `{"data":null}`} {
			f := newFixture("https://example.invalid", op, 200, strings.NewReader(data))
			r, err := op.call(f.service)
			if err != nil || r.raw() != data || f.calls != 1 || f.body.closed != 1 {
				t.Fatalf("empty object fields changed: %v", err)
			}
			if r.page != nil && ((data == `{"data":[]}`) != (r.page.Data != nil)) {
				t.Fatal("empty/null note arrays changed")
			}
			if r.types != nil && ((data == `{"data":[]}`) != (r.types.Data != nil)) {
				t.Fatal("empty/null type arrays changed")
			}
		}
	}
}

type failedReader struct{}

func (failedReader) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestV5NotesErrors(t *testing.T) {
	for _, op := range operations() {
		for _, status := range []int{201, 299, 302, 307, 400, 404, 503} {
			t.Run(fmt.Sprintf("%s/%d", op.name, status), func(t *testing.T) {
				f := newFixture("https://example.invalid", op, status, strings.NewReader(`{"private":"synthetic"}`))
				r, err := op.call(f.service)
				if f.calls != 1 || f.body.closed != 1 {
					t.Fatal("follow-up request or open body")
				}
				if status < 300 {
					if err != nil || r.raw() != `{"private":"synthetic"}` {
						t.Fatalf("2xx response failed: %v", err)
					}
					return
				}
				var failure *notes.HTTPError
				if r.raw() != "" || !errors.Is(err, route4me.InvalidStatusCode) || !errors.As(err, &failure) || failure.StatusCode != status || string(failure.Body) != `{"private":"synthetic"}` || strings.Contains(err.Error(), "private") {
					t.Fatal("HTTP failure details lost or echoed")
				}
			})
		}
		bad := []string{"", `null`, `[]`, `false`, `{`}
		switch op.name {
		case "note":
			bad = append(bad, `{"note_id":"private-invalid-number"}`, `{"custom_types":{}}`)
		case "types":
			bad = append(bad, `{"code":"private-invalid-number"}`, `{"data":{}}`, `{"status":1}`)
		default:
			bad = append(bad, `{"total":"private-invalid-number"}`, `{"data":{}}`, `{"data":[1]}`)
		}
		for _, data := range bad {
			f := newFixture("https://example.invalid", op, 200, strings.NewReader(data))
			r, err := op.call(f.service)
			if r.raw() != "" || err == nil || strings.Contains(err.Error(), "private-invalid-number") || f.calls != 1 || f.body.closed != 1 {
				t.Fatal("invalid response accepted or echoed")
			}
		}
		for _, status := range []int{200, 503} {
			f := newFixture("https://example.invalid", op, status, io.MultiReader(strings.NewReader("partial"), failedReader{}))
			r, err := op.call(f.service)
			if r.raw() != "" || !errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, route4me.InvalidStatusCode) || f.calls != 1 || f.body.closed != 1 {
				t.Fatal("partial read error lost")
			}
		}
		f := newFixture("https://example.invalid", op, 200, strings.NewReader(""))
		f.err = context.DeadlineExceeded
		r, err := op.call(f.service)
		var cause *url.Error
		var timeout interface{ Timeout() bool }
		if r.raw() != "" || !errors.Is(err, context.DeadlineExceeded) || !errors.As(err, &cause) || !errors.As(err, &timeout) || !timeout.Timeout() || strings.Contains(err.Error(), "api_key") || f.calls != 1 {
			t.Fatal("transport cause lost or request echoed")
		}
	}
}

func TestV5NotesValidation(t *testing.T) {
	for _, id := range []string{"", " ", "\t\n", "\u00a0", ".", ".."} {
		for _, call := range []func(*notes.Service) (result, error){
			func(s *notes.Service) (result, error) { r, e := s.Get(id); return result{note: r}, e },
			func(s *notes.Service) (result, error) { r, e := s.GetByRoute(id, nil); return result{page: r}, e },
			func(s *notes.Service) (result, error) { r, e := s.GetByDestination(id, nil); return result{page: r}, e },
		} {
			f := newFixture("https://example.invalid", operations()[0], 200, strings.NewReader(""))
			r, err := call(f.service)
			if r.raw() != "" || err == nil || f.calls != 0 {
				t.Fatal("invalid ID reached transport")
			}
		}
	}
	for _, n := range []int64{0, -1} {
		for _, options := range []*notes.PageOptions{{Page: &n}, {PerPage: &n}} {
			for _, call := range []func(*notes.Service) (*notes.Page, error){
				func(s *notes.Service) (*notes.Page, error) { return s.GetByRoute("route", options) },
				func(s *notes.Service) (*notes.Page, error) { return s.GetByDestination("destination", options) },
			} {
				f := newFixture("https://example.invalid", operations()[0], 200, strings.NewReader(""))
				r, err := call(f.service)
				if r != nil || err == nil || f.calls != 0 {
					t.Fatal("invalid pagination reached transport")
				}
			}
		}
	}
	for _, op := range operations() {
		f := newFixture("https://example.invalid", op, 200, strings.NewReader(""))
		f.service.Client.BaseURL = "://invalid"
		r, err := op.call(f.service)
		if r.raw() != "" || err == nil || f.calls != 0 {
			t.Fatal("invalid base URL reached transport")
		}
	}
}
