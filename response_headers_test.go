package route4me

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestDoNoDecodeWithHeaders(t *testing.T) {
	for _, status := range []int{200, 202, 409} {
		client := NewClientWithOptions("example-key", DefaultTimeout, "https://example.invalid")
		headers := http.Header{"X-Job-Id": {"job-1"}, "Location": {"/jobs/job-1"}, "X-Values": {"first", "second"}}
		client.Client.Transport = responseStatusTransport(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: status, Header: headers, Body: io.NopCloser(strings.NewReader("body"))}, nil
		})
		body, code, received, err := client.DoNoDecodeWithHeaders(http.MethodGet, "/", nil)
		wantErr := InvalidStatusCode
		if status == http.StatusOK {
			wantErr = nil
		}
		if string(body) != "body" || code != status || err != wantErr || received.Get("X-job-id") != "job-1" || received.Get("Location") != "/jobs/job-1" {
			t.Fatalf("response = (%q, %d, %v, %v)", body, code, received, err)
		}
		received["X-Values"][0] = "changed"
		received.Set("Location", "/changed")
		if headers["X-Values"][0] != "first" || headers.Get("Location") != "/jobs/job-1" {
			t.Fatal("returned headers share mutable response values")
		}
	}
}

func TestDoNoDecodeWithHeadersReadFailure(t *testing.T) {
	client := NewClientWithOptions("example-key", DefaultTimeout, "https://example.invalid")
	client.Client.Transport = responseStatusTransport(func(*http.Request) (*http.Response, error) {
		body := io.MultiReader(strings.NewReader("partial"), brokenResponseBody{})
		return &http.Response{StatusCode: 202, Header: http.Header{"X-Job-Id": {"job-1"}}, Body: io.NopCloser(body)}, nil
	})
	body, status, headers, err := client.DoNoDecodeWithHeaders(http.MethodPost, "/", &struct{}{})
	if string(body) != "partial" || status != 202 || headers.Get("X-job-id") != "job-1" || err != io.ErrUnexpectedEOF {
		t.Fatalf("partial response = (%q, %d, %v, %v)", body, status, headers, err)
	}
}

func TestDoNoDecodeWithHeadersTransportFailure(t *testing.T) {
	client := NewClientWithOptions("example-key", DefaultTimeout, "https://example.invalid")
	want := errors.New("offline failure")
	client.Client.Transport = responseStatusTransport(func(*http.Request) (*http.Response, error) { return nil, want })
	body, status, headers, err := client.DoNoDecodeWithHeaders(http.MethodGet, "/", nil)
	if body != nil || status != 0 || headers != nil || !errors.Is(err, want) {
		t.Fatalf("transport response = (%q, %d, %v, %v)", body, status, headers, err)
	}
}
