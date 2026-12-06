package depots_test

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/depots"
)

func simulationFixture(status int) (*depots.JobService, *int) {
	service := depots.NewJobServiceWithOptions("example +&", 0, "https://simulation.invalid/prefix")
	calls := 0
	service.Client.Client.Transport = depotTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if calls != 1 || r.Method != http.MethodPost || r.URL.String() != "https://simulation.invalid/prefix/depots/api/v0.1/optimization/" ||
			r.Body == nil || r.ContentLength <= 0 || r.GetBody != nil {
			return nil, errors.New("unexpected simulation request")
		}
		defer r.Body.Close()
		if err := r.ParseMultipartForm(4096); err != nil {
			return nil, err
		}
		defer r.MultipartForm.RemoveAll()
		want := url.Values{"api_key": {"example +&"}, "fuel": {"0.000"}, "name": {""}}
		if !reflect.DeepEqual(url.Values(r.MultipartForm.Value), want) || len(r.MultipartForm.File) != 2 {
			return nil, errors.New("unexpected simulation fields")
		}
		for _, part := range []struct{ field, file, data string }{
			{"depots", "north.csv", "id,name\r\n9,North\r\n"},
			{"locations", "stops.csv", "id,name\n1,雪\n"},
		} {
			files := r.MultipartForm.File[part.field]
			if len(files) != 1 || files[0].Filename != part.file {
				return nil, errors.New("unexpected simulation upload")
			}
			f, err := files[0].Open()
			if err != nil {
				return nil, err
			}
			data, err := io.ReadAll(f)
			f.Close()
			if err != nil || string(data) != part.data {
				return nil, errors.New("unexpected simulation CSV data")
			}
		}
		return &http.Response{StatusCode: status, Header: http.Header{"Location": {"https://unused.invalid/"}}, Body: io.NopCloser(strings.NewReader(`{"result":{"job":"sample"}}`)), Request: r}, nil
	})
	return service, &calls
}

func exampleSimulationInput() depots.SimulationInput {
	return depots.SimulationInput{
		Depots:    depots.SimulationCSV{Name: `sample\north.csv`, Content: strings.NewReader("id,name\r\n9,North\r\n")},
		Locations: depots.SimulationCSV{Name: "demo/stops.csv", Content: strings.NewReader("id,name\n1,雪\n")},
		Fields:    map[string]string{"fuel": "0.000", "name": ""},
	}
}

func TestDepotJobSimulation(t *testing.T) {
	for _, status := range []int{201, 307, 400} {
		service, calls := simulationFixture(status)
		result, err := service.CreateSimulation(exampleSimulationInput())
		if result == nil || result.StatusCode != status || string(result.Body) != `{"result":{"job":"sample"}}` || *calls != 1 ||
			(status == 201 && err != nil) || (status != 201 && !errors.Is(err, route4me.InvalidStatusCode)) {
			t.Fatalf("unexpected outcome for HTTP %d", status)
		}
	}
	service, calls := simulationFixture(201)
	for _, name := range []string{"", "api_key", "depots", "locations", "bad\r\nfield"} {
		in := exampleSimulationInput()
		in.Fields[name] = ""
		if _, err := service.CreateSimulation(in); err == nil {
			t.Fatal("accepted invalid text field")
		}
	}
	in := exampleSimulationInput()
	unread := bytes.NewBufferString("unread")
	in.Depots.Content = unread
	in.Locations.Name = ""
	if _, err := service.CreateSimulation(in); err == nil || unread.String() != "unread" {
		t.Fatal("invalid second filename consumed first upload")
	}
	in = exampleSimulationInput()
	in.Depots.Content = jobReadFailure{}
	if _, err := service.CreateSimulation(in); !errors.Is(err, io.ErrUnexpectedEOF) || *calls != 0 {
		t.Fatal("upload failure was lost or reached transport")
	}
}

func ExampleJobService_CreateSimulation() {
	service, _ := simulationFixture(201)
	response, err := service.CreateSimulation(exampleSimulationInput())
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(string(response.Body))
	// Output: {"result":{"job":"sample"}}
}
