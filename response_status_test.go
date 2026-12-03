package route4me

import (
	"errors"
	"io"
	"io/ioutil"
	"net/http"
	"strings"
	"testing"
)

type responseStatusTransport func(*http.Request) (*http.Response, error)

func (f responseStatusTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestDoNoDecodeWithStatus(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
		want   error
	}{
		{"success", 200, "response", nil},
		{"empty 404", 404, "", InvalidStatusCode},
		{"non-JSON 503", 503, "<p>Service unavailable</p>", InvalidStatusCode},
		{"JSON 422", 422, `{"errors":["invalid field"]}`, InvalidStatusCode},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := NewClientWithOptions("example-key", DefaultTimeout, "https://example.invalid")
			client.Client.Transport = responseStatusTransport(func(*http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: tc.status, Body: ioutil.NopCloser(strings.NewReader(tc.body))}, nil
			})
			body, status, err := client.DoNoDecodeWithStatus(http.MethodGet, "/", nil)
			if status != tc.status || string(body) != tc.body || err != tc.want {
				t.Fatalf("response = (%q, %d, %v), want (%q, %d, %v)", body, status, err, tc.body, tc.status, tc.want)
			}
			body, err = client.DoNoDecode(http.MethodGet, "/", nil)
			if string(body) != tc.body || err != tc.want {
				t.Fatalf("legacy response = (%q, %v)", body, err)
			}
		})
	}
}

func TestDoNoDecodeWithStatusTransportFailure(t *testing.T) {
	client := NewClientWithOptions("example-key", DefaultTimeout, "https://example.invalid")
	offlineErr := errors.New("no response")
	client.Client.Transport = responseStatusTransport(func(*http.Request) (*http.Response, error) {
		return nil, offlineErr
	})
	body, status, err := client.DoNoDecodeWithStatus(http.MethodGet, "/", nil)
	if !errors.Is(err, offlineErr) || status != 0 || body != nil {
		t.Fatalf("response = (%q, %d, %v)", body, status, err)
	}
}

type brokenResponseBody struct{}

func (brokenResponseBody) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestPartialResponseBody(t *testing.T) {
	for _, code := range []int{http.StatusOK, http.StatusCreated, http.StatusBadGateway} {
		client := NewClientWithOptions("example-key", DefaultTimeout, "https://example.invalid")
		client.Client.Transport = responseStatusTransport(func(*http.Request) (*http.Response, error) {
			body := io.MultiReader(strings.NewReader("partial"), brokenResponseBody{})
			return &http.Response{StatusCode: code, Body: ioutil.NopCloser(body)}, nil
		})
		body, status, err := client.DoNoDecodeWithStatus(http.MethodGet, "/", nil)
		if string(body) != "partial" || status != code || err != io.ErrUnexpectedEOF {
			t.Fatalf("partial response = (%q, %d, %v)", body, status, err)
		}
		body, err = client.DoNoDecode(http.MethodGet, "/", nil)
		want := InvalidStatusCode
		if code == http.StatusOK {
			want = io.ErrUnexpectedEOF
		}
		if string(body) != "partial" || err != want {
			t.Fatalf("legacy response = (%q, %v); want partial body and %v", body, err, want)
		}
	}
}
