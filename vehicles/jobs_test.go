package vehicles_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/vehicles"
)

func ExampleV5Service_GetJobStatus() {
	// Use vehicles.NewV5Service(apiKey) for account requests. This example
	// replaces its transport with a strict in-memory fixture.
	service, fixture := newV5VehicleFixture(http.MethodGet, "/job-tracker/status/job-1", nil, "", `{"status":"processing"}`)
	fixture.status = http.StatusAccepted
	response, err := service.GetJobStatus("job-1")
	if err != nil {
		fmt.Println("Job status lookup failed:", err)
		return
	}
	// Inspect the payload according to the operation that submitted the job.
	// HTTP 202 alone is not treated as proof that the job is complete.
	fmt.Printf("HTTP %d: %s\n", response.StatusCode, response.Body)
	// Output: HTTP 202: {"status":"processing"}
}

func ExampleV5Service_GetJobResult() {
	service, fixture := newV5VehicleFixture(http.MethodGet, "/job-tracker/result/job-1", nil, "", `{"result":"completed"}`)
	fixture.status = http.StatusAccepted
	response, err := service.GetJobResult("job-1")
	if err != nil {
		fmt.Println("Job result lookup failed:", err)
		return
	}
	fmt.Printf("HTTP %d: %s\n", response.StatusCode, response.Body)
	// Output: HTTP 202: {"result":"completed"}
}

var vehicleJobCalls = []struct {
	name string
	call func(*vehicles.V5Service, string) (*vehicles.VehicleJobResponse, error)
}{
	{"status", (*vehicles.V5Service).GetJobStatus},
	{"result", (*vehicles.V5Service).GetJobResult},
}

func TestV5VehiclesJobRequest(t *testing.T) {
	for _, operation := range vehicleJobCalls {
		t.Run(operation.name, func(t *testing.T) {
			service, fixture := newV5VehicleFixture(http.MethodGet, "/job-tracker/"+operation.name+"/job%2F1%20%3F%23%25", nil, "", `{}`)
			client := service.Client.Client
			client.Timeout = 37 * time.Second
			response, err := operation.call(service, "job/1 ?#%")
			if err != nil || response == nil || response.StatusCode != http.StatusOK || string(response.Body) != `{}` || fixture.calls != 1 {
				t.Fatalf("job response = %+v, %v; calls = %d", response, err, fixture.calls)
			}
			if service.Client.Client != client || client.Transport != fixture || client.Timeout != 37*time.Second {
				t.Fatal("configured client, transport or timeout changed")
			}
			for _, jobID := range []string{"", ".", ".."} {
				if response, err := operation.call(service, jobID); err == nil || response != nil {
					t.Errorf("accepted invalid job ID %q", jobID)
				}
			}
			if fixture.calls != 1 {
				t.Fatal("invalid job IDs sent requests")
			}
		})
	}
}

func TestV5VehiclesJobResponse(t *testing.T) {
	for _, operation := range vehicleJobCalls {
		for _, status := range []int{http.StatusOK, http.StatusAccepted} {
			for _, payload := range []string{
				`{"status":"processing"}`, `{"result":"completed"}`, `{"status":false,"result":null}`, `{"result":[]}`, `null`,
				" \n" + `{"status":true,"result":{"id":9007199254740993,"decimal":1.2300,"code":"007"},"unknown":[false,null],"next":"https://other.invalid/job"}` + "\t ",
			} {
				service, fixture := newV5VehicleFixture(http.MethodGet, "/job-tracker/"+operation.name+"/job-1", nil, "", payload)
				fixture.status = status
				body := &v5VehicleObservedBody{reader: strings.NewReader(payload)}
				fixture.responseBody = body
				response, err := operation.call(service, "job-1")
				if err != nil || response == nil || response.StatusCode != status || string(response.Body) != payload || fixture.calls != 1 || !body.closed {
					t.Fatalf("%s HTTP %d response = %+v, %v; calls = %d; closed = %v", operation.name, status, response, err, fixture.calls, body.closed)
				}
				if cap(response.Body) != len(response.Body) {
					t.Fatal("response exposes spare read-buffer capacity")
				}
				fixture.responseBody = nil
				again, err := operation.call(service, "job-1")
				if err != nil || again == nil || string(again.Body) != payload || fixture.calls != 2 {
					t.Fatalf("second response = %+v, %v", again, err)
				}
				response.Body[0] = '!'
				if string(again.Body) != payload {
					t.Fatal("responses share mutable storage")
				}
			}
		}
	}
}

func TestV5VehiclesJobErrors(t *testing.T) {
	transportError := errors.New("synthetic vehicle job failure")
	for _, operation := range vehicleJobCalls {
		for _, tc := range []struct {
			name        string
			status      int
			body        string
			readFailure bool
		}{
			{"transport", 0, "", false},
			{"not found", http.StatusNotFound, `{"error":"synthetic missing job"}`, false},
			{"invalid ID", http.StatusNotAcceptable, `{"error":"synthetic invalid job"}`, false},
			{"HTML", http.StatusBadGateway, `<html>synthetic failure</html>`, false},
			{"created status", http.StatusCreated, `{}`, false},
			{"no content", http.StatusNoContent, "", false},
			{"empty accepted", http.StatusAccepted, "", false},
			{"JSON", http.StatusOK, `{`, false},
			{"accepted JSON", http.StatusAccepted, `{`, false},
			{"trailing JSON", http.StatusAccepted, `{"status":true} {}`, false},
			{"read", http.StatusOK, "", true},
			{"accepted read", http.StatusAccepted, "", true},
			{"HTTP read", http.StatusBadGateway, "", true},
		} {
			t.Run(operation.name+"/"+tc.name, func(t *testing.T) {
				service, fixture := newV5VehicleFixture(http.MethodGet, "/job-tracker/"+operation.name+"/job-1", nil, "", tc.body)
				fixture.status = tc.status
				body := &v5VehicleObservedBody{reader: strings.NewReader(tc.body)}
				fixture.responseBody = body
				if tc.readFailure {
					body.reader = v5VehicleReadFailure{}
				}
				if tc.name == "transport" {
					fixture.transportErr = transportError
				}
				response, err := operation.call(service, "job-1")
				if err == nil || response != nil || fixture.calls != 1 {
					t.Fatalf("job error response = %v, %v; calls = %d", response, err, fixture.calls)
				}
				if tc.name != "transport" && !body.closed {
					t.Fatal("response body was not closed")
				}
				switch {
				case tc.name == "transport":
					if !errors.Is(err, transportError) {
						t.Fatalf("transport error lost: %v", err)
					}
				case tc.readFailure:
					if !errors.Is(err, io.ErrUnexpectedEOF) {
						t.Fatalf("read error lost: %v", err)
					}
				case tc.status != http.StatusOK && tc.status != http.StatusAccepted:
					var statusError *vehicles.HTTPError
					if !errors.Is(err, route4me.InvalidStatusCode) || !errors.As(err, &statusError) || statusError.StatusCode != tc.status || string(statusError.Body) != tc.body {
						t.Fatalf("HTTP status/body lost: %v", err)
					}
				default:
					var syntaxError *json.SyntaxError
					if !errors.As(err, &syntaxError) {
						t.Fatalf("JSON error lost: %v", err)
					}
				}
			})
		}
	}
}
