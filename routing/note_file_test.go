package routing_test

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
	"github.com/route4me/route4me-go-sdk/routing"
)

type noteFileReader struct {
	io.Reader
	reads, seeks int
	closed       bool
}

func (reader *noteFileReader) Read(data []byte) (int, error) {
	reader.reads++
	return reader.Reader.Read(data)
}

func (reader *noteFileReader) Seek(int64, int) (int64, error) {
	reader.seeks++
	return 0, errors.New("unexpected attachment seek")
}

func (reader *noteFileReader) Close() error {
	reader.closed = true
	return nil
}

type noteReadFailure struct{}

func (noteReadFailure) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func newNoteFileFixture(contents, filename, fileContents, response string) (*routing.Service, *noteFixture) {
	form := url.Values{"strUpdateType": {"unclassified"}}
	if contents != "" {
		form.Set("strNoteContents", contents)
	}
	service, fixture := newNoteFixture(http.MethodPost, "/actions/addRouteNotes.php",
		url.Values{"route_id": {"synthetic-route"}, "address_id": {"7"}}, form, response)
	fixture.filename, fixture.fileContents = filename, fileContents
	return service, fixture
}

func TestAddressNoteOptionsCoordinates(t *testing.T) {
	zero := 0.0
	for _, test := range []struct {
		name     string
		lat, lng *float64
		want     url.Values
	}{
		{"neither", nil, nil, nil},
		{"latitude", &zero, nil, url.Values{"dev_lat": {"0.0000"}}},
		{"longitude", nil, &zero, url.Values{"dev_lng": {"0.0000"}}},
		{"both", &zero, &zero, url.Values{"dev_lat": {"0.0000"}, "dev_lng": {"0.0000"}}},
	} {
		for _, filename := range []string{"", "proof.txt"} {
			t.Run(test.name+"/"+filename, func(t *testing.T) {
				service, fixture := newNoteFileFixture("delivered", filename, "proof", `{"status":false,"note":{"note_id":701}}`)
				for key, values := range test.want {
					fixture.query[key] = values
				}
				options := routing.AddressNoteOptions{
					RouteID: "synthetic-route", AddressID: "7",
					Latitude: test.lat, Longitude: test.lng,
				}
				reader := &noteFileReader{Reader: strings.NewReader("proof")}
				if filename != "" {
					options.Attachment = &routing.NoteAttachment{Filename: "folder/" + filename, Reader: reader}
				}
				note, err := service.AddAddressNoteWithOptions(options, "delivered")
				if err != nil || note == nil || note.ID != 701 || fixture.calls != 1 {
					t.Fatalf("note = %#v, calls = %d, error = %v", note, fixture.calls, err)
				}
				if zero != 0 || reader.seeks != 0 || reader.closed {
					t.Fatal("device coordinate or reader ownership changed")
				}
			})
		}
	}
}

func TestAddressNoteOptionsInvalidAttachment(t *testing.T) {
	service, fixture := newNoteFileFixture("", "proof.txt", "", "")
	reader := &noteFileReader{Reader: strings.NewReader("unread")}
	for _, file := range []*routing.NoteAttachment{{Filename: "proof.txt"}, {Reader: reader}} {
		options := routing.AddressNoteOptions{RouteID: "synthetic-route", AddressID: "7", Attachment: file}
		if note, err := service.AddAddressNoteWithOptions(options, ""); err == nil || note != nil || fixture.calls != 0 || reader.reads != 0 {
			t.Fatal("incomplete attachment reached transport or consumed the reader")
		}
	}
}

func TestAddressNotesFileRequest(t *testing.T) {
	const contents = "Delivered & signed: café 雪\nsecond line"
	const data = "binary\x00\xff\r\nattachment"
	const filename = "delivery \"雪\".bin"
	service, fixture := newNoteFileFixture(contents, filename, data,
		`{"status":true,"note_id":"701","upload_id":"synthetic-upload","note":{"note_id":701,"route_id":"synthetic-route","route_destination_id":7,"contents":"Delivered","activity_type":"dropoff","lat":40.125,"lng":-73.5,"upload_id":"synthetic-upload","upload_type":"ANY_FILE","upload_url":"https://example.invalid/delivery.bin","upload_extension":"bin"}}`)
	fixture.baseURL, service.Client.BaseURL = "https://custom.invalid/prefix", "https://custom.invalid/prefix"
	fixture.query.Set("api_key", "synthetic +&?=key")
	fixture.query.Set("dev_lat", "40.1250")
	fixture.query.Set("dev_lng", "-73.5000")
	fixture.query.Set("device_type", "web")
	fixture.form.Set("strUpdateType", "dropoff")
	service.Client.APIKey = "synthetic +&?=key"
	service.Client.Client.Timeout = 9 * time.Second
	query := &routing.NoteQuery{RouteID: "synthetic-route", AddressID: "7", Latitude: 40.125, Longitude: -73.5, DeviceType: "web", ActivityType: routing.DropOff}
	before := *query
	reader := &noteFileReader{Reader: strings.NewReader("skip" + data)}
	if _, err := io.ReadFull(reader, make([]byte, 4)); err != nil {
		t.Fatal(err)
	}
	body := &noteFileReader{Reader: strings.NewReader(fixture.response)}
	fixture.responseBody = body
	client, httpClient := service.Client, service.Client.Client
	note, err := service.AddAddressNoteWithFile(query, contents, `C:\synthetic\`+filename, reader)
	if err != nil || note == nil || note.ID != 701 || note.UploadID != "synthetic-upload" || note.UploadType != "ANY_FILE" || note.UploadExtension != "bin" || note.UploadURL != "https://example.invalid/delivery.bin" || note.Latitude != 40.125 || note.Longitude != -73.5 {
		t.Fatal("attachment response did not decode")
	}
	if !reflect.DeepEqual(*query, before) || reader.closed || reader.seeks != 0 || fixture.calls != 1 || !body.closed {
		t.Fatal("attachment ownership, request count or response closure changed")
	}
	if service.Client != client || client.Client != httpClient || httpClient.Transport != fixture || httpClient.Timeout != 9*time.Second || client.BaseURL != fixture.baseURL || client.APIKey != "synthetic +&?=key" {
		t.Fatal("configured note client changed")
	}
}

func TestAddressNotesFileDefaults(t *testing.T) {
	for _, contents := range []string{"", "text"} {
		for _, response := range []string{`{"status":false,"note":{"note_id":701}}`, `{"status":false}`, `{"status":true,"note":null}`} {
			service, fixture := newNoteFileFixture(contents, "empty.txt", "", response)
			reader := &noteFileReader{Reader: strings.NewReader("")}
			note, err := service.AddAddressNoteWithFile(&routing.NoteQuery{RouteID: "synthetic-route", AddressID: "7"}, contents, "empty.txt", reader)
			wantNote := strings.Contains(response, "note_id")
			if err != nil || (note != nil) != wantNote || (note != nil && note.ID != 701) || reader.closed || reader.seeks != 0 || fixture.calls != 1 {
				t.Fatal("file-only, empty attachment or status behavior changed")
			}
		}
	}
}

func TestAddressNotesFileInputErrors(t *testing.T) {
	for _, filename := range []string{"", ".", "..", "/", "bad\rname", "bad\nname"} {
		service, fixture := newNoteFileFixture("text", "unused", "", "")
		reader := &noteFileReader{Reader: strings.NewReader("unread")}
		if note, err := service.AddAddressNoteWithFile(&routing.NoteQuery{}, "text", filename, reader); err == nil || note != nil || fixture.calls != 0 || reader.reads != 0 || reader.closed {
			t.Fatal("invalid filename consumed attachment or reached transport")
		}
	}
	service, fixture := newNoteFileFixture("text", "unused", "", "")
	reader := &noteFileReader{Reader: strings.NewReader("unread")}
	if note, err := service.AddAddressNoteWithFile(nil, "text", "file.txt", reader); err == nil || note != nil || reader.reads != 0 || reader.closed {
		t.Fatal("nil query consumed the reader")
	}
	if note, err := service.AddAddressNoteWithFile(&routing.NoteQuery{}, "text", "file.txt", nil); err == nil || note != nil || fixture.calls != 0 {
		t.Fatal("nil attachment reached transport")
	}
	reader = &noteFileReader{Reader: io.MultiReader(strings.NewReader("partial"), noteReadFailure{})}
	if note, err := service.AddAddressNoteWithFile(&routing.NoteQuery{}, "text", "file.txt", reader); !errors.Is(err, io.ErrUnexpectedEOF) || note != nil || fixture.calls != 0 || reader.closed || reader.seeks != 0 {
		t.Fatal("attachment read failure lost ownership or reached transport")
	}
}

func TestAddressNotesFileResponseErrors(t *testing.T) {
	transportErr := errors.New("synthetic transport failure")
	cases := []struct {
		name, response string
		status         int
		want           error
	}{
		{"http", "not JSON", 500, route4me.InvalidStatusCode},
		{"status", `{"note":{"note_id":701}}`, 201, route4me.InvalidStatusCode},
		{"api", `{"errors":["first","second"]}`, 400, nil},
		{"json", "{", 200, nil},
		{"transport", "", 200, transportErr},
		{"read", "", 200, io.ErrUnexpectedEOF},
		{"read-before-status", "", 500, io.ErrUnexpectedEOF},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			service, fixture := newNoteFileFixture("text", "file.txt", "file", test.response)
			fixture.status = test.status
			body := &noteFileReader{Reader: strings.NewReader(test.response)}
			fixture.responseBody = body
			if test.name == "transport" {
				fixture.transportErr = transportErr
			} else if strings.HasPrefix(test.name, "read") {
				body.Reader = io.MultiReader(strings.NewReader("partial"), noteReadFailure{})
			}
			reader := &noteFileReader{Reader: strings.NewReader("file")}
			note, err := service.AddAddressNoteWithFile(&routing.NoteQuery{RouteID: "synthetic-route", AddressID: "7"}, "text", "file.txt", reader)
			if err == nil || note != nil || fixture.calls != 1 || reader.closed || reader.seeks != 0 || (test.name != "transport" && !body.closed) {
				t.Fatal("file request failure changed ownership or closure")
			}
			if test.want != nil && !errors.Is(err, test.want) {
				t.Fatal("file request error cause changed")
			}
			if test.name == "transport" {
				var requestErr *url.Error
				if !errors.As(err, &requestErr) || strings.Contains(err.Error(), "api_key") || strings.Contains(err.Error(), "example.invalid") || strings.Contains(err.Error(), "synthetic") {
					t.Fatal("transport error lost its type or exposed request details")
				}
			}
			if test.name == "api" && err.Error() != "first,second" {
				t.Fatal("note API errors were lost")
			}
			if test.name == "json" {
				var syntaxErr *json.SyntaxError
				if !errors.As(err, &syntaxErr) {
					t.Fatal("note JSON error was lost")
				}
			}
		})
	}
}

func TestAddressNotesFileRedirect(t *testing.T) {
	service, fixture := newNoteFileFixture("text", "file.txt", "file", "redirect reply")
	fixture.status = http.StatusTemporaryRedirect
	fixture.responseHeader = http.Header{"Location": {"https://other.invalid/replay"}}
	body := &noteFileReader{Reader: strings.NewReader(fixture.response)}
	fixture.responseBody = body
	redirects := 0
	original := errors.New("caller redirect policy")
	service.Client.Client.CheckRedirect = func(*http.Request, []*http.Request) error {
		redirects++
		return original
	}
	reader := &noteFileReader{Reader: strings.NewReader("file")}
	note, err := service.AddAddressNoteWithFile(&routing.NoteQuery{RouteID: "synthetic-route", AddressID: "7"}, "text", "file.txt", reader)
	if !errors.Is(err, route4me.InvalidStatusCode) || note != nil || fixture.calls != 1 || redirects != 0 || !body.closed || reader.closed || reader.seeks != 0 {
		t.Fatal("file upload replayed or changed reader ownership")
	}
	if service.Client.Client.CheckRedirect(nil, nil) != original || redirects != 1 {
		t.Fatal("caller redirect policy changed")
	}
}

func ExampleService_AddAddressNoteWithFile() {
	// An application supplies an open file or another reader and closes it itself.
	// This fixture sends synthetic file bytes only to the in-memory transport.
	service, _ := newNoteFileFixture("Signed delivery record", "delivery.txt", "Synthetic receipt\n",
		`{"status":true,"note":{"note_id":703,"contents":"Signed delivery record","upload_id":"synthetic-upload","upload_type":"ANY_FILE","upload_extension":"txt","upload_url":"https://example.invalid/delivery.txt"}}`)
	attachment := strings.NewReader("Synthetic receipt\n")
	note, err := service.AddAddressNoteWithFile(&routing.NoteQuery{RouteID: "synthetic-route", AddressID: "7"}, "Signed delivery record", "delivery.txt", attachment)
	if err != nil {
		fmt.Println("Add file note failed:", err)
		return
	}
	if note == nil {
		fmt.Println("No note returned")
		return
	}
	fmt.Printf("Added %d: %s (%s)\n", note.ID, note.Contents, note.UploadExtension)
	// Output: Added 703: Signed delivery record (txt)
}

func ExampleService_AddAddressNote_customCoordinates() {
	// The cited APIs use dev_lat/dev_lng for caller-supplied device coordinates.
	// This is not a separate spatial object or custom-note-type payload.
	service, _ := newNoteFixture(http.MethodPost, "/actions/addRouteNotes.php",
		url.Values{"route_id": {"synthetic-route"}, "address_id": {"7"}, "dev_lat": {"12.2500"}, "dev_lng": {"-45.5000"}},
		url.Values{"strNoteContents": {"Position supplied by caller"}, "strUpdateType": {"unclassified"}},
		`{"status":true,"note":{"note_id":704,"contents":"Position supplied by caller","lat":12.25,"lng":-45.5}}`)
	note, err := service.AddAddressNote(&routing.NoteQuery{RouteID: "synthetic-route", AddressID: "7", Latitude: 12.25, Longitude: -45.5}, "Position supplied by caller")
	if err != nil {
		fmt.Println("Add coordinate note failed:", err)
		return
	}
	if note == nil {
		fmt.Println("No note returned")
		return
	}
	fmt.Printf("Note %d at %.2f, %.2f\n", note.ID, note.Latitude, note.Longitude)
	// Output: Note 704 at 12.25, -45.50
}
