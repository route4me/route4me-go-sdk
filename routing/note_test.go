package routing_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"reflect"
	"testing"

	"github.com/route4me/route4me-go-sdk/routing"
)

func TestAddressNotesIDCompatibility(t *testing.T) {
	for _, test := range []struct {
		name, payload string
		want          int
	}{
		{"canonical", `{"note_id":701,"contents":"text"}`, 701},
		{"legacy", `{"note_it":702,"contents":"text"}`, 702},
		{"canonical precedence", `{"note_id":701,"note_it":702,"contents":"text"}`, 701},
		{"reverse order", `{"note_it":702,"note_id":701,"contents":"text"}`, 701},
		{"explicit zero", `{"note_id":0,"note_it":702,"contents":"text"}`, 0},
		{"canonical ignores invalid legacy", `{"note_id":701,"note_it":"invalid","contents":"text"}`, 701},
		{"null canonical preserves prior ID", `{"note_id":null,"note_it":702,"contents":"text"}`, 99},
		{"missing ID preserves prior ID", `{"contents":"text"}`, 99},
	} {
		t.Run(test.name, func(t *testing.T) {
			note := routing.Note{ID: 99, RouteID: "demo-route"}
			if err := json.Unmarshal([]byte(test.payload), &note); err != nil {
				t.Fatal(err)
			}
			if note.ID != test.want || note.Contents != "text" || note.RouteID != "demo-route" {
				t.Fatalf("decoded note = %#v", note)
			}
		})
	}
	for _, payload := range []string{`{"note_id":"invalid"}`, `{"note_it":"invalid"}`} {
		var note routing.Note
		if err := json.Unmarshal([]byte(payload), &note); err == nil {
			t.Errorf("invalid identifier accepted: %s", payload)
		}
	}
	data, err := json.Marshal(routing.Note{ID: 701})
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatal(err)
	}
	if string(fields["note_it"]) != "701" || fields["note_id"] != nil {
		t.Fatalf("existing marshal behavior changed: %s", data)
	}
}

func TestAddressNotesDefaults(t *testing.T) {
	for _, contents := range []string{"Text with & = + accents: café\nand a new line", ""} {
		form := url.Values{"strUpdateType": []string{"unclassified"}}
		if contents != "" {
			form.Set("strNoteContents", contents)
		}
		service, fixture := newNoteFixture(http.MethodPost, "/actions/addRouteNotes.php",
			url.Values{"route_id": []string{"demo-route"}, "address_id": []string{"7"}}, form,
			`{"status":false,"note":{"note_id":701,"contents":"returned text"}}`)
		query := &routing.NoteQuery{RouteID: "demo-route", AddressID: "7"}
		before := *query
		note, err := service.AddAddressNote(query, contents)
		if err != nil || note == nil || note.ID != 701 || fixture.calls != 1 {
			t.Fatalf("note = %#v, calls = %d, error = %v", note, fixture.calls, err)
		}
		if !reflect.DeepEqual(*query, before) {
			t.Fatalf("caller query changed: %#v", query)
		}
	}
	service, fixture := newNoteFixture(http.MethodPost, "/actions/addRouteNotes.php",
		url.Values{"route_id": []string{"demo-route"}, "address_id": []string{"7"}},
		url.Values{"strNoteContents": []string{"text"}, "strUpdateType": []string{"unclassified"}}, `{"status":false}`)
	if note, err := service.AddAddressNote(&routing.NoteQuery{RouteID: "demo-route", AddressID: "7"}, "text"); err != nil || note != nil || fixture.calls != 1 {
		t.Fatalf("missing note behavior changed: note = %#v, error = %v", note, err)
	}
}

func TestAddressNotesEmptyAndUploadMetadata(t *testing.T) {
	query := &routing.NoteQuery{RouteID: "demo-route", AddressID: "7"}
	for _, response := range []string{`{"notes":[]}`, `{"notes":null}`, `{}`} {
		service, fixture := newNoteFixture(http.MethodGet, "/api.v4/address.php",
			url.Values{"route_id": []string{"demo-route"}, "route_destination_id": []string{"7"}, "notes": []string{"1"}}, nil, response)
		notes, err := service.GetAddressNotes(query)
		if err != nil || len(notes) != 0 || fixture.calls != 1 {
			t.Fatalf("empty notes = %#v, calls = %d, error = %v", notes, fixture.calls, err)
		}
	}
	service, _ := newNoteFixture(http.MethodGet, "/api.v4/address.php",
		url.Values{"route_id": []string{"demo-route"}, "route_destination_id": []string{"7"}, "notes": []string{"1"}}, nil,
		`{"notes":[{"note_id":701,"route_id":"demo-route","route_destination_id":7,"ts_added":1700000000,"contents":"text","lat":40.125,"lng":-73.5,"device_type":"web","upload_id":"demo-upload","upload_type":"ANY_FILE","upload_url":"https://example.invalid/file.csv","upload_extension":"csv"}]}`)
	notes, err := service.GetAddressNotes(query)
	if err != nil || len(notes) != 1 {
		t.Fatalf("notes = %#v, error = %v", notes, err)
	}
	note := notes[0]
	if note.ID != 701 || note.RouteID != "demo-route" || note.RouteDestinationID != 7 || note.TimestampAdded != 1700000000 || note.Latitude != 40.125 || note.Longitude != -73.5 || note.DeviceType != "web" || note.Contents != "text" {
		t.Fatalf("note data changed: %#v", note)
	}
	if note.UploadID != "demo-upload" || note.UploadType != "ANY_FILE" || note.UploadURL != "https://example.invalid/file.csv" || note.UploadExtension != "csv" {
		t.Fatalf("upload metadata changed: %#v", note)
	}
}

func TestAddressNotesRequireQuery(t *testing.T) {
	service, fixture := newNoteFixture(http.MethodGet, "/api.v4/address.php", nil, nil, "")
	if notes, err := service.GetAddressNotes(nil); err == nil || notes != nil {
		t.Fatalf("GetAddressNotes(nil) = %v, %v", notes, err)
	}
	if note, err := service.AddAddressNote(nil, "text"); err == nil || note != nil {
		t.Fatalf("AddAddressNote(nil) = %v, %v", note, err)
	}
	if fixture.calls != 0 {
		t.Fatalf("requests with a nil query = %d, want 0", fixture.calls)
	}
}

func TestAddressNotesErrors(t *testing.T) {
	transportErr := errors.New("synthetic note transport failure")
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		for _, failure := range []string{"transport", "http", "invalid JSON"} {
			t.Run(method+"/"+failure, func(t *testing.T) {
				path := "/api.v4/address.php"
				query := url.Values{"route_id": []string{"demo-route"}, "route_destination_id": []string{"7"}, "notes": []string{"1"}}
				var form url.Values
				if method == http.MethodPost {
					path = "/actions/addRouteNotes.php"
					query = url.Values{"route_id": []string{"demo-route"}, "address_id": []string{"7"}}
					form = url.Values{"strNoteContents": []string{"text"}, "strUpdateType": []string{"unclassified"}}
				}
				service, fixture := newNoteFixture(method, path, query, form, "{")
				if failure == "transport" {
					fixture.transportErr = transportErr
				} else if failure == "http" {
					fixture.status = http.StatusBadRequest
					fixture.response = `{"errors":["note unavailable"]}`
				}
				var err error
				noteQuery := &routing.NoteQuery{RouteID: "demo-route", AddressID: "7"}
				if method == http.MethodGet {
					_, err = service.GetAddressNotes(noteQuery)
				} else {
					_, err = service.AddAddressNote(noteQuery, "text")
				}
				if err == nil || fixture.calls != 1 {
					t.Fatalf("calls = %d, error = %v", fixture.calls, err)
				}
				switch failure {
				case "transport":
					if !errors.Is(err, transportErr) {
						t.Fatalf("transport error was lost: %v", err)
					}
				case "http":
					if err.Error() != "note unavailable" {
						t.Fatalf("API error was lost: %v", err)
					}
				case "invalid JSON":
					var syntaxErr *json.SyntaxError
					if !errors.As(err, &syntaxErr) {
						t.Fatalf("expected JSON syntax error, got %v", err)
					}
				}
			})
		}
	}
}
