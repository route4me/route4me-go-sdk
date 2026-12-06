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

type mutationResult struct {
	note    *notes.NoteResult
	deleted *notes.DeleteResult
}

func (r mutationResult) raw() string {
	if r.note != nil {
		return string(r.note.Raw)
	}
	if r.deleted != nil {
		return string(r.deleted.Raw)
	}
	return ""
}

type mutationCase struct {
	name, method, path, payload string
	call                        func(*notes.Service) (mutationResult, error)
}

func mutationCases() []mutationCase {
	return []mutationCase{
		{"create", http.MethodPost, "/api/v5.0/notes", `{"route_id":"route","strNoteContents":"synthetic"}`, func(s *notes.Service) (mutationResult, error) {
			r, e := s.Create(&notes.CreateParams{RouteID: "route", Contents: "synthetic"})
			return mutationResult{note: r}, e
		}},
		{"update", http.MethodPost, "/api/v5.0/notes/note", `{}`, func(s *notes.Service) (mutationResult, error) {
			r, e := s.Update("note", &notes.UpdateParams{})
			return mutationResult{note: r}, e
		}},
		{"delete", http.MethodDelete, "/api/v5.0/notes/note", "", func(s *notes.Service) (mutationResult, error) {
			r, e := s.Delete("note")
			return mutationResult{deleted: r}, e
		}},
	}
}

// This transport has no fallback and accepts exactly one synthetic request.
func mutationFixture(baseURL string, tc mutationCase, status int, reader io.Reader) *fixture {
	const key = "synthetic +&? key"
	f := &fixture{body: &responseBody{Reader: reader}}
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
	f.service.Client.Client.Transport = transportFunc(func(request *http.Request) (*http.Response, error) {
		f.calls++
		if f.calls != 1 || request.Method != tc.method || request.URL.Scheme != base.Scheme || request.URL.Host != base.Host || request.URL.EscapedPath() != base.EscapedPath()+tc.path || request.URL.RawQuery != "api_key="+url.QueryEscape(key) || request.Header.Get("Accept") != "application/json" || request.Header.Get("Authorization") != "" {
			return nil, errors.New("unexpected note mutation request")
		}
		if tc.payload == "" {
			if request.Body != nil || request.ContentLength != 0 || request.Header.Get("Content-Type") != "" {
				return nil, errors.New("unexpected delete body")
			}
		} else {
			if request.Body == nil {
				return nil, errors.New("missing note JSON body")
			}
			defer request.Body.Close()
			body, err := io.ReadAll(request.Body)
			if err != nil || string(body) != tc.payload || request.ContentLength != int64(len(body)) || request.GetBody != nil || request.Header.Get("Content-Type") != "application/json" {
				return nil, errors.New("unexpected note JSON body")
			}
		}
		if f.err != nil {
			return nil, f.err
		}
		return &http.Response{StatusCode: status, Body: f.body, Header: http.Header{"Location": {"https://example.invalid/never-follow"}}, Request: request}, nil
	})
	return f
}

func TestV5NotesMutationsRequests(t *testing.T) {
	empty, file := "", "synthetic-file-reference"
	zero, large := int64(0), int64(9223372036854775807)
	coordinate := float64(0)
	ids := []int64{large, 0, large}
	emptyIDs := []int64{}
	create := notes.CreateParams{RouteID: "route", Contents: "synthetic", AddressID: &large, DestinationUUID: &empty, UpdateType: &empty, Latitude: &coordinate, Longitude: &coordinate, Speed: &coordinate, Altitude: &coordinate, File: &file, UploadType: &empty, DeviceType: &empty, CustomNoteTypes: &ids, UTCTime: &zero}
	update := notes.UpdateParams{Contents: &empty, UpdateType: &empty, File: &file, DeviceType: &empty, CustomNoteTypes: &emptyIDs}
	cases := append(mutationCases(), []mutationCase{
		{"create-fields", http.MethodPost, "/api/v5.0/notes", `{"route_id":"route","strNoteContents":"synthetic","address_id":9223372036854775807,"destination_uuid":"","strUpdateType":"","dev_lat":0,"dev_lng":0,"remote_speed":0,"remote_altitude":0,"file":"synthetic-file-reference","upload_type":"","device_type":"","custom_note_type":[9223372036854775807,0,9223372036854775807],"utc_time":0}`, func(s *notes.Service) (mutationResult, error) {
			r, e := s.Create(&create)
			return mutationResult{note: r}, e
		}},
		{"update-empty", http.MethodPost, "/api/v5.0/notes/opaque%20%2F%3F%23%25+", `{"strNoteContents":"","strUpdateType":"","file":"synthetic-file-reference","device_type":"","custom_note_type":[]}`, func(s *notes.Service) (mutationResult, error) {
			r, e := s.Update("opaque /?#%+", &update)
			return mutationResult{note: r}, e
		}},
		{"delete-escaped", http.MethodDelete, "/api/v5.0/notes/opaque%20%2F%3F%23%25+", "", func(s *notes.Service) (mutationResult, error) {
			r, e := s.Delete("opaque /?#%+")
			return mutationResult{deleted: r}, e
		}},
	}...)
	beforeCreate, _ := json.Marshal(create)
	beforeUpdate, _ := json.Marshal(update)
	for _, baseURL := range []string{"", "https://example.invalid/custom"} {
		for _, tc := range cases {
			t.Run(tc.name+baseURL, func(t *testing.T) {
				f := mutationFixture(baseURL, tc, 200, strings.NewReader(`{"note_id":9007199254740993,"ts_added":1844674407370955161600000}`))
				client, transport := f.service.Client.Client, f.service.Client.Client.Transport
				client.CheckRedirect = func(*http.Request, []*http.Request) error { return nil }
				redirect := reflect.ValueOf(client.CheckRedirect).Pointer()
				r, err := tc.call(f.service)
				if err != nil || r.raw() != `{"note_id":9007199254740993,"ts_added":1844674407370955161600000}` || f.calls != 1 || f.body.closed != 1 {
					t.Fatalf("mutation failed: %v", err)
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
	afterCreate, _ := json.Marshal(create)
	afterUpdate, _ := json.Marshal(update)
	if string(beforeCreate) != string(afterCreate) || string(beforeUpdate) != string(afterUpdate) || !reflect.DeepEqual(ids, []int64{large, 0, large}) {
		t.Fatal("caller input changed")
	}
}

func TestV5NotesMutationsResponses(t *testing.T) {
	for _, tc := range mutationCases() {
		for _, data := range []string{`{}`, `{"note_id":"9007199254740993","contents":"","ts_added":0,"custom_types":[],"unknown":{"exact":1844674407370955161600000}}`, `{"status":false,"note_id":9007199254740993}`, `{"status":null,"note_id":null}`} {
			f := mutationFixture("https://example.invalid", tc, 200, strings.NewReader(data))
			r, err := tc.call(f.service)
			if err != nil || r.raw() != data || f.calls != 1 || f.body.closed != 1 {
				t.Fatalf("response changed: %v", err)
			}
			if r.note != nil && strings.Contains(data, `"ts_added":0`) && (r.note.AddedAt == nil || *r.note.AddedAt != "0" || r.note.ID == nil || *r.note.ID != "9007199254740993") {
				t.Fatal("numeric timestamp or ID lost")
			}
			if r.deleted != nil && strings.Contains(data, `"status":false`) && (r.deleted.Status == nil || *r.deleted.Status || r.deleted.NoteID == nil || *r.deleted.NoteID != "9007199254740993") {
				t.Fatal("false acknowledgment lost")
			}
		}
	}
}

func TestV5NotesMutationsErrors(t *testing.T) {
	for _, tc := range mutationCases() {
		for _, status := range []int{201, 299, 302, 307, 400, 503} {
			f := mutationFixture("https://example.invalid", tc, status, strings.NewReader(`{"private":"synthetic"}`))
			r, err := tc.call(f.service)
			if f.calls != 1 || f.body.closed != 1 {
				t.Fatal("follow-up request or open body")
			}
			if status < 300 {
				if err != nil || r.raw() != `{"private":"synthetic"}` {
					t.Fatalf("2xx response failed: %v", err)
				}
				continue
			}
			var failure *notes.HTTPError
			if r.raw() != "" || !errors.Is(err, route4me.InvalidStatusCode) || !errors.As(err, &failure) || failure.StatusCode != status || string(failure.Body) != `{"private":"synthetic"}` || strings.Contains(err.Error(), "private") {
				t.Fatal("HTTP response lost or echoed")
			}
		}
		bad := []string{"", `null`, `[]`, `false`, `{`, `{"note_id":"private-invalid-number"}`}
		if tc.name == "delete" {
			bad = append(bad, `{"status":"private-invalid"}`)
		} else {
			bad = append(bad, `{"ts_added":true}`)
		}
		for _, data := range bad {
			f := mutationFixture("https://example.invalid", tc, 200, strings.NewReader(data))
			r, err := tc.call(f.service)
			if r.raw() != "" || err == nil || strings.Contains(err.Error(), "private-invalid") || f.calls != 1 || f.body.closed != 1 {
				t.Fatal("invalid response accepted or echoed")
			}
		}
		for _, status := range []int{200, 503} {
			f := mutationFixture("https://example.invalid", tc, status, io.MultiReader(strings.NewReader("partial"), failedReader{}))
			r, err := tc.call(f.service)
			if r.raw() != "" || !errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, route4me.InvalidStatusCode) || f.calls != 1 || f.body.closed != 1 {
				t.Fatal("read error lost")
			}
		}
		f := mutationFixture("https://example.invalid", tc, 200, strings.NewReader(""))
		cause := errors.New("synthetic private cause")
		f.err = cause
		r, err := tc.call(f.service)
		var wrapped *url.Error
		if r.raw() != "" || !errors.Is(err, cause) || !errors.As(err, &wrapped) || strings.Contains(err.Error(), "private") || strings.Contains(err.Error(), "api_key") || f.calls != 1 {
			t.Fatal("transport cause lost or echoed")
		}
	}
}

func TestV5NotesMutationsValidation(t *testing.T) {
	nilIDs := []int64(nil)
	nan := math.NaN()
	for _, input := range []*notes.CreateParams{nil, {}, {RouteID: " ", Contents: "x"}, {RouteID: "r", Contents: "\t"}, {RouteID: "r", Contents: "x", CustomNoteTypes: &nilIDs}, {RouteID: "r", Contents: "x", Latitude: &nan}} {
		f := mutationFixture("https://example.invalid", mutationCases()[0], 200, strings.NewReader(""))
		r, err := f.service.Create(input)
		if r != nil || err == nil || f.calls != 0 {
			t.Fatal("invalid creation reached transport")
		}
	}
	for _, id := range []string{"", " ", ".", ".."} {
		f := mutationFixture("https://example.invalid", mutationCases()[1], 200, strings.NewReader(""))
		if r, err := f.service.Update(id, &notes.UpdateParams{}); r != nil || err == nil || f.calls != 0 {
			t.Fatal("invalid update ID reached transport")
		}
		if r, err := f.service.Delete(id); r != nil || err == nil || f.calls != 0 {
			t.Fatal("invalid delete ID reached transport")
		}
	}
	for _, input := range []*notes.UpdateParams{nil, {CustomNoteTypes: &nilIDs}} {
		f := mutationFixture("https://example.invalid", mutationCases()[1], 200, strings.NewReader(""))
		r, err := f.service.Update("note", input)
		if r != nil || err == nil || f.calls != 0 {
			t.Fatal("invalid update reached transport")
		}
	}
}

func TestV5NotesTimestampVariants(t *testing.T) {
	for _, timestamp := range []string{`"opaque-time"`, `""`, `null`, `0`, `-1`, `1844674407370955161600000`, `1e3`} {
		data := `{"note_id":1,"ts_added":` + timestamp + `}`
		for _, op := range operations()[:3] {
			reply := data
			if op.name != "note" {
				reply = `{"data":[` + data + `]}`
			}
			f := newFixture("https://example.invalid", op, 200, strings.NewReader(reply))
			r, err := op.call(f.service)
			if err != nil || r.raw() != reply || f.calls != 1 || f.body.closed != 1 {
				t.Fatalf("timestamp decode failed: %v", err)
			}
			var note *notes.Note
			if r.note != nil {
				note = &r.note.Note
			} else {
				note = &r.page.Data[0]
			}
			if timestamp == `null` {
				if note.AddedAt != nil {
					t.Fatal("null timestamp changed")
				}
				continue
			}
			want := timestamp
			if timestamp[0] == '"' {
				if err := json.Unmarshal([]byte(timestamp), &want); err != nil {
					t.Fatal(err)
				}
			}
			if note.AddedAt == nil || *note.AddedAt != want {
				t.Fatal("timestamp text lost precision or representation")
			}
		}
	}
	prior := "prior"
	note := notes.Note{AddedAt: &prior}
	if err := json.Unmarshal([]byte(`{"ts_added":true}`), &note); err == nil || note.AddedAt != &prior {
		t.Fatal("invalid timestamp changed the receiver")
	}
	if err := json.Unmarshal([]byte(`{}`), &note); err != nil || note.AddedAt != &prior {
		t.Fatal("missing timestamp changed existing receiver")
	}
	if err := json.Unmarshal([]byte(`{"ts_added":null}`), &note); err != nil || note.AddedAt != nil {
		t.Fatal("explicit null timestamp was not retained")
	}
}

func ExampleService_Create() {
	f := mutationFixture("https://example.invalid", mutationCases()[0], 200, strings.NewReader(`{"note_id":9007199254740993,"ts_added":0}`))
	note, err := f.service.Create(&notes.CreateParams{RouteID: "route", Contents: "synthetic"})
	if err != nil {
		fmt.Println("creation failed")
		return
	}
	fmt.Println(*note.ID, *note.AddedAt)
	// Output: 9007199254740993 0
}

func ExampleService_Update() {
	tc := mutationCases()[1]
	tc.payload = `{"strNoteContents":""}`
	f := mutationFixture("https://example.invalid", tc, 200, strings.NewReader(`{"note_id":1,"contents":""}`))
	empty := ""
	note, err := f.service.Update("note", &notes.UpdateParams{Contents: &empty})
	if err != nil {
		fmt.Println("update failed")
		return
	}
	fmt.Printf("%s %q\n", *note.ID, *note.Contents)
	// Output: 1 ""
}

func ExampleService_Delete() {
	f := mutationFixture("https://example.invalid", mutationCases()[2], 200, strings.NewReader(`{"status":true,"note_id":1}`))
	result, err := f.service.Delete("note")
	if err != nil {
		fmt.Println("deletion failed")
		return
	}
	fmt.Println(*result.Status, *result.NoteID)
	// Output: true 1
}
