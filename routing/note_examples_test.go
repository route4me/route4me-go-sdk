package routing_test

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/routing"
)

type noteFixture struct {
	method, path, response string
	query, form            url.Values
	status, calls          int
	transportErr           error
	baseURL                string
	filename, fileContents string
	responseBody           io.ReadCloser
	responseHeader         http.Header
}

// newNoteFixture supplies synthetic responses entirely in memory. In an
// application, initialize routing.Service.Client with route4me.NewClient(apiKey).
// Neither example calls a provider or requires a real route or API key.
func newNoteFixture(method, path string, query, form url.Values, response string) (*routing.Service, *noteFixture) {
	expectedQuery := url.Values{"api_key": []string{"example-key"}, "format": []string{"json"}}
	for key, values := range query {
		expectedQuery[key] = append([]string(nil), values...)
	}
	fixture := &noteFixture{method: method, path: path, query: expectedQuery, form: form, response: response, status: http.StatusOK, baseURL: "https://example.invalid"}
	client := route4me.NewClientWithOptions("example-key", route4me.DefaultTimeout, "https://example.invalid")
	client.Client.Transport = fixture
	return &routing.Service{Client: client}, fixture
}

func (fixture *noteFixture) RoundTrip(request *http.Request) (*http.Response, error) {
	fixture.calls++
	if request.Body != nil {
		defer request.Body.Close()
	}
	if fixture.calls != 1 || request.Method != fixture.method || request.URL.Scheme+"://"+request.URL.Host+request.URL.EscapedPath() != fixture.baseURL+fixture.path {
		return nil, fmt.Errorf("unexpected note request")
	}
	if !reflect.DeepEqual(request.URL.Query(), fixture.query) {
		return nil, fmt.Errorf("unexpected note query")
	}
	if fixture.form == nil {
		if request.Header.Get("Content-Type") != "" {
			return nil, fmt.Errorf("unexpected note content type")
		}
		if request.Body != nil {
			body, err := io.ReadAll(request.Body)
			if err != nil || len(body) != 0 {
				return nil, fmt.Errorf("unexpected note body: %v", err)
			}
		}
	} else {
		reader, err := request.MultipartReader()
		if err != nil {
			return nil, err
		}
		form := url.Values{}
		files := 0
		for {
			part, err := reader.NextPart()
			if err == io.EOF {
				break
			}
			if err != nil {
				return nil, err
			}
			if part.FileName() != "" {
				files++
				contents, readErr := io.ReadAll(part)
				part.Close()
				if readErr != nil || files != 1 || fixture.filename == "" || part.FormName() != "strFilename" || part.FileName() != fixture.filename ||
					part.Header.Get("Content-Type") != "application/octet-stream" || string(contents) != fixture.fileContents {
					return nil, fmt.Errorf("unexpected note attachment")
				}
				continue
			}
			value, err := io.ReadAll(part)
			part.Close()
			if err != nil {
				return nil, err
			}
			form.Add(part.FormName(), string(value))
		}
		if !reflect.DeepEqual(form, fixture.form) || (fixture.filename != "" && files != 1) {
			return nil, fmt.Errorf("unexpected note form")
		}
	}
	if fixture.transportErr != nil {
		return nil, fixture.transportErr
	}
	body := fixture.responseBody
	if body == nil {
		body = io.NopCloser(strings.NewReader(fixture.response))
	}
	headers := fixture.responseHeader
	if headers == nil {
		headers = http.Header{"Content-Type": []string{"application/json"}}
	}
	return &http.Response{
		StatusCode: fixture.status,
		Header:     headers,
		Body:       body,
		Request:    request,
	}, nil
}

// GetAddressNotes requests notes=1 and the route destination ID from the v4
// address endpoint. The notes are nested in the returned address object.
func ExampleService_GetAddressNotes() {
	service, _ := newNoteFixture(http.MethodGet, "/api.v4/address.php",
		url.Values{"route_id": []string{"demo-route"}, "route_destination_id": []string{"7"}, "notes": []string{"1"}}, nil,
		`{"route_destination_id":7,"notes":[{"note_id":701,"contents":"Delivered at reception","activity_type":"dropoff"}]}`)
	notes, err := service.GetAddressNotes(&routing.NoteQuery{RouteID: "demo-route", AddressID: "7"})
	if err != nil {
		fmt.Println("Get notes failed:", err)
		return
	}
	for _, note := range notes {
		fmt.Printf("%d: %s\n", note.ID, note.Contents)
	}

	// Output:
	// 701: Delivered at reception
}

// AddAddressNote sends text and an activity type in multipart fields, with
// optional caller-supplied device coordinates in the query. The cited clients
// use dev_lat/dev_lng for these coordinates; no separate spatial payload is
// established. Use AddAddressNoteWithFile for a multipart attachment.
func ExampleService_AddAddressNote() {
	service, _ := newNoteFixture(http.MethodPost, "/actions/addRouteNotes.php",
		url.Values{"route_id": []string{"demo-route"}, "address_id": []string{"7"}, "dev_lat": []string{"40.1250"}, "dev_lng": []string{"-73.5000"}, "device_type": []string{"web"}},
		url.Values{"strNoteContents": []string{"Delivered at reception"}, "strUpdateType": []string{"dropoff"}},
		`{"status":true,"note_id":"702","note":{"note_id":702,"route_id":"demo-route","route_destination_id":7,"contents":"Delivered at reception","activity_type":"dropoff","lat":40.125,"lng":-73.5,"device_type":"web"}}`)
	note, err := service.AddAddressNote(&routing.NoteQuery{
		RouteID: "demo-route", AddressID: "7", Latitude: 40.125, Longitude: -73.5,
		DeviceType: "web", ActivityType: routing.DropOff,
	}, "Delivered at reception")
	if err != nil {
		fmt.Println("Add note failed:", err)
		return
	}
	if note == nil {
		fmt.Println("No note returned")
		return
	}
	fmt.Printf("Added %d: %s (%s)\n", note.ID, note.Contents, note.ActivityType)

	// Output:
	// Added 702: Delivered at reception (dropoff)
}

// Pass a pointer to zero to record a delivery on the equator.
func ExampleService_AddAddressNoteWithOptions() {
	service, _ := newNoteFixture(http.MethodPost, "/actions/addRouteNotes.php",
		url.Values{"route_id": {"demo-route"}, "address_id": {"7"}, "dev_lat": {"0.0000"}, "dev_lng": {"36.2500"}, "device_type": {"web"}},
		url.Values{"strNoteContents": {"Delivered"}, "strUpdateType": {"dropoff"}},
		`{"status":true,"note":{"note_id":703}}`)
	latitude, longitude := 0.0, 36.25
	note, err := service.AddAddressNoteWithOptions(routing.AddressNoteOptions{
		RouteID: "demo-route", AddressID: "7",
		Latitude: &latitude, Longitude: &longitude,
		DeviceType: "web", ActivityType: routing.DropOff,
	}, "Delivered")
	if err != nil || note == nil {
		fmt.Println("Could not add note")
		return
	}
	fmt.Println(note.ID)

	// Output:
	// 703
}
