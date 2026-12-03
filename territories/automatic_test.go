package territories_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/route4me/route4me-go-sdk/territories"
)

// automaticExample validates every request and never delegates to a network
// transport. All responses and credentials below are synthetic.
func automaticExample(method, suffix, requestBody string, status int, headers http.Header, responseBody string) *territories.V5Service {
	service := territories.NewV5ServiceWithOptions("example-key", time.Second, "https://example.invalid/modules")
	service.Client.Client.Transport = exampleTransport(func(request *http.Request) (*http.Response, error) {
		var body []byte
		if request.Body != nil {
			defer request.Body.Close()
			var err error
			body, err = io.ReadAll(request.Body)
			if err != nil {
				return nil, err
			}
		}
		if request.Method != method || request.URL.Scheme != "https" || request.URL.Host != "example.invalid" ||
			request.URL.EscapedPath() != "/modules/api/v5.0/automatic-territories"+suffix ||
			!reflect.DeepEqual(request.URL.Query(), url.Values{"api_key": {"example-key"}, "format": {"json"}}) ||
			strings.TrimSpace(string(body)) != requestBody {
			return nil, fmt.Errorf("unexpected automatic territory request")
		}
		if method == http.MethodPost && request.Header.Get("Content-Type") != "application/json" {
			return nil, fmt.Errorf("unexpected automatic territory content type")
		}
		return &http.Response{StatusCode: status, Header: headers, Body: io.NopCloser(strings.NewReader(responseBody))}, nil
	})
	return service
}

func ExampleV5Service_CreateAutomaticTerritoriesJob() {
	service := automaticExample(http.MethodPost, "", `{"addresses":[{"id":"point-1","lat":38.123456789,"lng":-121.987654321}],"mode":0,"params":[]}`,
		http.StatusAccepted, http.Header{"X-Job-Id": {"job-1"}, "Location": {"/modules/api/v5.0/automatic-territories/job-tracker/status/job-1"}}, "")
	job, err := service.CreateAutomaticTerritoriesJob(&territories.AutomaticTerritoriesRequest{
		Addresses: []territories.AutomaticTerritoryAddress{{ID: "point-1", Latitude: 38.123456789, Longitude: -121.987654321}},
	})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(job.JobID, job.StatusCode)
	// Output: job-1 202
}

func ExampleV5Service_GetAutomaticTerritoriesJobStatus() {
	service := automaticExample(http.MethodGet, "/job-tracker/status/job-1", "", http.StatusOK, nil, `{"status":"processing"}`)
	status, err := service.GetAutomaticTerritoriesJobStatus("job-1")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(status.Status)
	// Output: processing
}

func ExampleV5Service_GetAutomaticTerritoriesJobResult() {
	service := automaticExample(http.MethodGet, "/job-tracker/result/job-1", "", http.StatusOK, nil,
		`{"job_id":"job-1","clusters":[{"cluster_id":"1","addresses_count":2}]}`)
	result, err := service.GetAutomaticTerritoriesJobResult("job-1")
	if err != nil {
		fmt.Println(err)
		return
	}
	// Decode just the fields the application needs; the complete JSON is retained.
	var data struct {
		JobID    string            `json:"job_id"`
		Clusters []json.RawMessage `json:"clusters"`
	}
	if err := json.Unmarshal(result, &data); err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(data.JobID, len(data.Clusters))
	// Output: job-1 1
}

func TestAutomaticTerritoriesCreate(t *testing.T) {
	for _, tc := range []struct {
		name    string
		status  int
		headers http.Header
		body    string
		jobID   string
	}{
		{"header with empty body", 202, http.Header{"X-Job-Id": {"header-job"}}, "", "header-job"},
		{"header with array body", 202, http.Header{"X-Job-Id": {"header-job"}}, "[]", "header-job"},
		{"header with non-JSON body", 202, http.Header{"X-Job-Id": {"header-job"}}, "accepted", "header-job"},
		{"JSON acknowledgement", 200, nil, `{"job_id":"body-job"}`, "body-job"},
		{"header takes precedence", 202, http.Header{"X-Job-Id": {"header-job"}}, `{"job_id":"body-job"}`, "header-job"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service := automaticExample(http.MethodPost, "", `{"addresses":[],"mode":0,"params":[]}`, tc.status, tc.headers, tc.body)
			request := &territories.AutomaticTerritoriesRequest{}
			job, err := service.CreateAutomaticTerritoriesJob(request)
			if err != nil {
				t.Fatal(err)
			}
			if job.JobID != tc.jobID || job.StatusCode != tc.status || string(job.Body) != tc.body {
				t.Fatalf("acknowledgement = %+v", job)
			}
			if request.Params != nil || request.Addresses != nil {
				t.Fatal("default normalization mutated caller request")
			}
		})
	}

	service := automaticExample(http.MethodPost, "", `{"addresses":[{"id":9007199254740993,"lat":0,"lng":-121.987654321}],"mode":1,"params":[2,"value"]}`,
		202, http.Header{"X-Job-Id": {"job-1"}, "Location": {"/status/job-1"}}, "[]")
	job, err := service.CreateAutomaticTerritoriesJob(&territories.AutomaticTerritoriesRequest{
		Addresses: []territories.AutomaticTerritoryAddress{{ID: json.Number("9007199254740993"), Longitude: -121.987654321}},
		Mode:      1, Params: []interface{}{2, "value"},
	})
	if err != nil || job.Location != "/status/job-1" {
		t.Fatalf("parameterized creation = (%+v, %v)", job, err)
	}
}

func TestAutomaticTerritoriesStatusRedirect(t *testing.T) {
	service := territories.NewV5ServiceWithOptions("example-key", time.Second, "https://example.invalid/modules")
	client := service.Client.Client
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	baseURL, err := url.Parse("https://example.invalid")
	if err != nil {
		t.Fatal(err)
	}
	jar.SetCookies(baseURL, []*http.Cookie{{Name: "example", Value: "cookie"}})
	client.Jar = jar
	redirects := 0
	client.CheckRedirect = func(*http.Request, []*http.Request) error { redirects++; return errors.New("caller redirect policy") }
	requests := 0
	client.Transport = exampleTransport(func(request *http.Request) (*http.Response, error) {
		requests++
		if requests != 1 || request.URL.Host != "example.invalid" || request.URL.EscapedPath() != "/modules/api/v5.0/automatic-territories/job-tracker/status/job%2F1%3F%23" {
			return nil, errors.New("unexpected status request or followed redirect")
		}
		if _, ok := request.Context().Deadline(); !ok {
			return nil, errors.New("caller timeout was lost")
		}
		if cookie, err := request.Cookie("example"); err != nil || cookie.Value != "cookie" {
			return nil, errors.New("caller cookie jar was lost")
		}
		return &http.Response{StatusCode: 303, Header: http.Header{"Location": {"https://other.invalid/result"}}, Body: io.NopCloser(strings.NewReader("redirect"))}, nil
	})
	status, err := service.GetAutomaticTerritoriesJobStatus("job/1?#")
	if err != nil {
		t.Fatal(err)
	}
	if status.Status != "" || status.StatusCode != 303 || status.Location != "https://other.invalid/result" || string(status.Body) != "redirect" || requests != 1 || redirects != 0 {
		t.Fatalf("redirect status = %+v, requests=%d, callbacks=%d", status, requests, redirects)
	}
	if service.Client.Client != client || client.Jar != jar || client.Timeout != time.Second {
		t.Fatal("status operation changed shared client settings")
	}
	if err := client.CheckRedirect(nil, nil); err == nil || redirects != 1 {
		t.Fatal("status operation replaced shared redirect policy")
	}
}

func TestAutomaticTerritoriesStatusAndResult(t *testing.T) {
	for _, state := range []string{"processing", "processed", "unknown-new-state"} {
		body := `{"status":"` + state + `","extra":9007199254740993}`
		service := automaticExample(http.MethodGet, "/job-tracker/status/job-1", "", 200, nil, body)
		status, err := service.GetAutomaticTerritoriesJobStatus("job-1")
		if err != nil || status.Status != state || string(status.Body) != body {
			t.Fatalf("status = (%+v, %v)", status, err)
		}
	}
	for _, body := range []string{
		`{"job_id":"job-1","clusters":[{"cluster_id":"1","addresses_count":9007199254740993,"centroid":{"lat":38.123456789,"lng":-121.987654321},"shape":{"future":"value"}}]}`,
		`{"clusters":[]}`, `[]`,
	} {
		service := automaticExample(http.MethodGet, "/job-tracker/result/job%2F1%3F%23", "", 200, nil, body)
		result, err := service.GetAutomaticTerritoriesJobResult("job/1?#")
		if err != nil || string(result) != body {
			t.Fatalf("result = (%s, %v)", result, err)
		}
	}
}

func TestAutomaticTerritoriesErrors(t *testing.T) {
	operations := []struct {
		name   string
		method string
		suffix string
		body   string
		call   func(*territories.V5Service) error
	}{
		{"create", http.MethodPost, "", `{"addresses":[],"mode":0,"params":[]}`, func(s *territories.V5Service) error {
			_, err := s.CreateAutomaticTerritoriesJob(&territories.AutomaticTerritoriesRequest{})
			return err
		}},
		{"status", http.MethodGet, "/job-tracker/status/job-1", "", func(s *territories.V5Service) error {
			_, err := s.GetAutomaticTerritoriesJobStatus("job-1")
			return err
		}},
		{"result", http.MethodGet, "/job-tracker/result/job-1", "", func(s *territories.V5Service) error {
			_, err := s.GetAutomaticTerritoriesJobResult("job-1")
			return err
		}},
	}
	for _, operation := range operations {
		t.Run(operation.name, func(t *testing.T) {
			for _, status := range []int{201, 204, 409, 500} {
				body := `{"errors":["not ready"]}`
				service := automaticExample(operation.method, operation.suffix, operation.body, status, nil, body)
				var apiErr *territories.AutomaticTerritoriesHTTPError
				if err := operation.call(service); !errors.As(err, &apiErr) || apiErr.StatusCode != status || string(apiErr.Body) != body {
					t.Fatalf("HTTP %d error = %v", status, err)
				}
			}
			service := territories.NewV5Service("example-key")
			want := errors.New("offline transport failure")
			service.Client.Client.Transport = exampleTransport(func(*http.Request) (*http.Response, error) { return nil, want })
			if err := operation.call(service); !errors.Is(err, want) {
				t.Fatalf("transport error = %v", err)
			}
			for _, status := range []int{200, 202, 303, 409} {
				service.Client.Client.Transport = exampleTransport(func(*http.Request) (*http.Response, error) {
					return &http.Response{StatusCode: status, Body: io.NopCloser(io.MultiReader(strings.NewReader("partial"), automaticBrokenBody{}))}, nil
				})
				if err := operation.call(service); !errors.Is(err, io.ErrUnexpectedEOF) {
					t.Fatalf("HTTP %d read error = %v", status, err)
				}
			}
			service = automaticExample(operation.method, operation.suffix, operation.body, 200, nil, "invalid JSON")
			if err := operation.call(service); err == nil {
				t.Fatal("invalid JSON was accepted")
			}
		})
	}
}

type automaticBrokenBody struct{}

func (automaticBrokenBody) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestAutomaticTerritoriesInvalidInput(t *testing.T) {
	service := territories.NewV5Service("example-key")
	requests := 0
	service.Client.Client.Transport = exampleTransport(func(*http.Request) (*http.Response, error) {
		requests++
		return nil, errors.New("unexpected request")
	})
	if _, err := service.CreateAutomaticTerritoriesJob(nil); err == nil {
		t.Fatal("nil request was accepted")
	}
	if _, err := service.GetAutomaticTerritoriesJobStatus(""); err == nil {
		t.Fatal("empty status job ID was accepted")
	}
	if _, err := service.GetAutomaticTerritoriesJobResult(""); err == nil {
		t.Fatal("empty result job ID was accepted")
	}
	if _, err := service.CreateAutomaticTerritoriesJob(&territories.AutomaticTerritoriesRequest{Params: []interface{}{func() {}}}); err == nil {
		t.Fatal("unencodable parameter was accepted")
	}
	if requests != 0 {
		t.Fatalf("invalid input made %d requests", requests)
	}
}
