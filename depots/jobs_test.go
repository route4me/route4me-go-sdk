package depots_test

import (
	"bytes"
	"context"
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

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/depots"
)

type jobReadCase struct {
	name, prefix string
	authenticate bool
	hasID        bool
	call         func(*depots.JobService, string) (*depots.Response, error)
}

var jobReadCases = []jobReadCase{
	{"get", "/depots/api/v0.1/jobs/", true, true, (*depots.JobService).Get},
	{"list", "/depots/api/v0.1/jobs/", true, false, func(s *depots.JobService, _ string) (*depots.Response, error) { return s.List() }},
	{"view", "/depots/api/v0.1/job/view/", false, true, (*depots.JobService).View},
	{"download", "/depots/api/v0.1/job/download/", false, true, (*depots.JobService).Download},
	{"channel", "/depots/api/v0.1/channel/", false, false, func(s *depots.JobService, _ string) (*depots.Response, error) { return s.GetChannel() }},
	{"docs", "/depots/docs/", false, false, func(s *depots.JobService, _ string) (*depots.Response, error) { return s.GetDocumentation() }},
	{"depot routes", "/depots/api/v0.1/routes/", true, true, (*depots.JobService).GetDepotRoutes},
}

type jobReadBody struct {
	io.Reader
	closed int
}

func (body *jobReadBody) Close() error { body.closed++; return nil }

type jobReadFixture struct {
	host, path    string
	query         url.Values
	calls, status int
	body          *jobReadBody
	header        http.Header
	failure       error
}

// This strict synthetic transport has no network fallback.
func (fixture *jobReadFixture) RoundTrip(request *http.Request) (*http.Response, error) {
	fixture.calls++
	if request.Body != nil {
		request.Body.Close()
	}
	if fixture.calls != 1 || request.Method != http.MethodGet || request.URL.Scheme != "https" || request.URL.Host != fixture.host || request.URL.EscapedPath() != fixture.path || !reflect.DeepEqual(request.URL.Query(), fixture.query) || request.Body != nil || request.ContentLength != 0 || request.GetBody != nil || request.Header.Get("Accept") != "" || request.Header.Get("Content-Type") != "" || request.Header.Get("Authorization") != "" {
		return nil, errors.New("unexpected synthetic depot-job request")
	}
	if fixture.failure != nil {
		return nil, fixture.failure
	}
	return &http.Response{StatusCode: fixture.status, Header: fixture.header, Body: fixture.body, Request: request}, nil
}

func newJobReadFixture(base string, operation jobReadCase, escapedID string, response []byte) (*depots.JobService, *jobReadFixture) {
	const key = "synthetic +&? key"
	service := depots.NewJobService(key)
	host, prefix := "apps.route4me.com", ""
	if base != "" {
		service = depots.NewJobServiceWithOptions(key, 13*time.Second, base)
		host, prefix = "example.invalid", "/prefix"
	}
	path := prefix + operation.prefix
	if operation.hasID {
		path += escapedID
	}
	query := url.Values{}
	if operation.authenticate {
		query.Set("api_key", key)
	}
	fixture := &jobReadFixture{host: host, path: path, query: query, status: 200,
		body:   &jobReadBody{Reader: bytes.NewReader(response)},
		header: http.Header{"X-Synthetic": {"original"}, "Content-Disposition": {`attachment; filename="synthetic.xlsx"`}, "Location": {"https://example.invalid/never-follow"}},
	}
	service.Client.Client.Transport = fixture
	return service, fixture
}

func TestDepotJobRequests(t *testing.T) {
	for _, operation := range jobReadCases {
		for _, base := range []string{"", "https://example.invalid/prefix"} {
			for _, id := range []struct{ input, escaped string }{
				{"0007", "0007"},
				{"184467440737095516160", "184467440737095516160"},
				{"job /?#%雪", "job%20%2F%3F%23%25%E9%9B%AA"},
			} {
				service, fixture := newJobReadFixture(base, operation, id.escaped, []byte(`[]`))
				client, timeout := service.Client.Client, service.Client.Client.Timeout
				jar, _ := cookiejar.New(nil)
				client.Jar = jar
				redirects := 0
				client.CheckRedirect = func(*http.Request, []*http.Request) error { redirects++; return nil }
				response, err := operation.call(service, id.input)
				if err != nil || response == nil || string(response.Body) != "[]" || fixture.calls != 1 || fixture.body.closed != 1 {
					t.Fatalf("%s request failed: %v", operation.name, err)
				}
				if service.Client.Client != client || client.Transport != fixture || client.Timeout != timeout || client.Jar != jar || redirects != 0 {
					t.Fatal("caller HTTP client changed")
				}
				_ = client.CheckRedirect(nil, nil)
				if redirects != 1 {
					t.Fatal("caller redirect policy changed")
				}
			}
		}
	}
}

func TestDepotJobResponses(t *testing.T) {
	for _, operation := range jobReadCases {
		for _, body := range [][]byte{
			[]byte(`[{"id":9007199254740993,"locations_count":0,"status":"synthetic-pending","future":{"precise":0.1234567890123456789}},{"id":"0007"}]`),
			[]byte(`[{"locations":[{"lat":0,"lng":1.234567890123456789}],"depots":[],"unknown":false}]`),
			{}, {'P', 'K', 3, 4, 0, 255, 128}, []byte("synthetic non-JSON"),
		} {
			for _, status := range []int{200, 202, 204, 206} {
				service, fixture := newJobReadFixture("", operation, "7", body)
				fixture.status = status
				response, err := operation.call(service, "7")
				if err != nil || response == nil || response.StatusCode != status || !bytes.Equal(response.Body, body) || response.Header.Get("Content-Disposition") != `attachment; filename="synthetic.xlsx"` || fixture.calls != 1 || fixture.body.closed != 1 {
					t.Fatalf("%s raw response changed: %v", operation.name, err)
				}
				fixture.header.Set("X-Synthetic", "changed")
				if response.Header.Get("X-Synthetic") != "original" {
					t.Fatal("response headers alias transport storage")
				}
				if len(response.Body) != 0 {
					before := body[0]
					response.Body[0] ^= 255
					if body[0] != before {
						t.Fatal("response body aliases transport source bytes")
					}
				}
			}
		}
	}
}

type jobReadFailure struct{}

func (jobReadFailure) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestDepotJobErrors(t *testing.T) {
	for _, operation := range jobReadCases {
		for _, status := range []int{301, 302, 303, 307, 308, 400, 404, 500} {
			service, fixture := newJobReadFixture("", operation, "7", []byte("synthetic failure"))
			fixture.status = status
			response, err := operation.call(service, "7")
			if !errors.Is(err, route4me.InvalidStatusCode) || response == nil || response.StatusCode != status || string(response.Body) != "synthetic failure" || response.Header.Get("Location") == "" || fixture.calls != 1 || fixture.body.closed != 1 {
				t.Fatal("HTTP response or redirect refusal changed")
			}
		}
		for _, status := range []int{200, 500} {
			service, fixture := newJobReadFixture("", operation, "7", []byte("partial"))
			fixture.status = status
			fixture.body.Reader = io.MultiReader(fixture.body.Reader, jobReadFailure{})
			response, err := operation.call(service, "7")
			if !errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, route4me.InvalidStatusCode) || response == nil || response.StatusCode != status || string(response.Body) != "partial" || response.Header.Get("X-Synthetic") != "original" || fixture.body.closed != 1 {
				t.Fatal("partial response/read precedence changed")
			}
		}
		service, fixture := newJobReadFixture("", operation, "7", nil)
		fixture.failure = context.DeadlineExceeded
		response, err := operation.call(service, "7")
		var timeout interface{ Timeout() bool }
		if response != nil || !errors.Is(err, context.DeadlineExceeded) || !errors.As(err, &timeout) || !timeout.Timeout() || strings.Contains(err.Error(), "api_key") || strings.Contains(err.Error(), "synthetic") || fixture.calls != 1 {
			t.Fatal("safe transport cause changed")
		}
		service, fixture = newJobReadFixture("", operation, "7", nil)
		service.Client.BaseURL = ":private-invalid"
		if _, err := operation.call(service, "7"); err == nil || strings.Contains(err.Error(), "private") || fixture.calls != 0 {
			t.Fatal("invalid URL was sent or rendered")
		}
	}
}

func TestDepotJobValidation(t *testing.T) {
	for _, operation := range jobReadCases {
		service, fixture := newJobReadFixture("", operation, "7", []byte(`[]`))
		if operation.hasID {
			for _, id := range []string{"", ".", ".."} {
				if _, err := operation.call(service, id); err == nil || fixture.calls != 0 {
					t.Fatal("invalid path ID reached transport")
				}
			}
		}
		service.Client.APIKey = ""
		response, err := operation.call(service, "7")
		if operation.authenticate {
			if err == nil || response != nil || fixture.calls != 0 {
				t.Fatal("missing API key reached authenticated endpoint")
			}
		} else if err != nil || response == nil || fixture.calls != 1 || fixture.body.closed != 1 {
			t.Fatal("queryless endpoint gained API-key requirement")
		}
	}
}

func ExampleJobService_Get() {
	service, _ := newJobReadFixture("", jobReadCases[0], "7", []byte(`[{"id":7,"status":"synthetic-pending"}]`))
	response, err := service.Get("7")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(string(response.Body))
	// Output: [{"id":7,"status":"synthetic-pending"}]
}

func ExampleJobService_List() {
	service, _ := newJobReadFixture("", jobReadCases[1], "", []byte(`[{"id":7},{"id":8}]`))
	response, err := service.List()
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(string(response.Body))
	// Output: [{"id":7},{"id":8}]
}

func ExampleJobService_View() {
	service, _ := newJobReadFixture("", jobReadCases[2], "synthetic-job", []byte(`[{"locations":[],"depots":[]}]`))
	response, err := service.View("synthetic-job")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(string(response.Body))
	// Output: [{"locations":[],"depots":[]}]
}

func ExampleJobService_Download() {
	service, _ := newJobReadFixture("", jobReadCases[3], "synthetic-job", []byte{'P', 'K', 3, 4, 0, 255})
	response, err := service.Download("synthetic-job")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("Bytes:", len(response.Body))
	fmt.Println(response.Header.Get("Content-Disposition"))
	// Output:
	// Bytes: 6
	// attachment; filename="synthetic.xlsx"
}
