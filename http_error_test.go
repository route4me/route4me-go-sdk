package route4me

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

func ExampleClient_DoWithHTTPError() {
	client := NewClientWithOptions("example-key", DefaultTimeout, "https://example.invalid")
	client.Client.Transport = responseStatusTransport(func(*http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusServiceUnavailable,
			Body:       io.NopCloser(strings.NewReader("<p>Unavailable</p>")),
		}, nil
	})
	var result struct {
		RouteID string `json:"route_id"`
	}
	err := client.DoWithHTTPError(http.MethodGet, "/api.v4/route.php", nil, &result)
	var failure *HTTPError
	if errors.As(err, &failure) {
		// The body can contain private information. Only print its length.
		fmt.Println(failure.StatusCode, len(failure.Body))
	}
	// Output:
	// 503 18
}

type httpErrorCase struct {
	name                string
	status              int
	body, legacyMessage string
}

func httpErrorCases() []httpErrorCase {
	const prefix = `{"detail":"`
	const suffix = `","errors":["first","second"]}`
	largeJSON := prefix + strings.Repeat("x", (64<<10)-len(prefix)-len(suffix)) + suffix
	return []httpErrorCase{
		{"HTML", 503, "<p>Temporary outage</p>\n", ""},
		{"HTML64KiB", 503, "<p>" + strings.Repeat("x", (64<<10)-7) + "</p>", ""},
		{"empty", 404, "", ""},
		{"binary", 502, "\x00\xff", ""},
		{"API errors", 422, `{"errors":["first","second"]}`, "first,second"},
		{"JSON64KiB", 422, largeJSON, "first,second"},
		{"non-200 success code", 201, `{"value":5}`, ""},
	}
}

func (test httpErrorCase) client() (*Client, *int) {
	client := NewClientWithOptions("example-key", DefaultTimeout, "https://example.invalid")
	calls := 0
	client.Client.Transport = responseStatusTransport(func(*http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: test.status, Body: io.NopCloser(strings.NewReader(test.body))}, nil
	})
	return client, &calls
}

func TestDoWithHTTPErrorResponse(t *testing.T) {
	for _, test := range httpErrorCases() {
		t.Run(test.name, func(t *testing.T) {
			client, calls := test.client()
			out := struct{ Value int }{Value: 7}
			err := client.DoWithHTTPError(http.MethodGet, "/example", nil, &out)
			var failure *HTTPError
			if !errors.As(err, &failure) || !errors.Is(err, InvalidStatusCode) {
				t.Fatalf("unexpected error: %v", err)
			}
			if *calls != 1 || out.Value != 7 || failure.StatusCode != test.status || string(failure.Body) != test.body {
				t.Fatal("expected one request, untouched output and the original status and bytes")
			}
			if err.Error() != fmt.Sprintf("route4me: HTTP status %d", test.status) {
				t.Fatalf("unexpected error text: %q", err.Error())
			}
			legacy := client.Do(http.MethodGet, "/example", nil, &out)
			if test.legacyMessage == "" {
				if legacy != InvalidStatusCode {
					t.Fatalf("legacy sentinel changed: %v", legacy)
				}
			} else if legacy == nil || legacy.Error() != test.legacyMessage {
				t.Fatalf("legacy API message changed: %v", legacy)
			}
			body, status, rawErr := client.DoNoDecodeWithStatus(http.MethodGet, "/example", nil)
			if *calls != 3 || status != test.status || rawErr != InvalidStatusCode || string(body) != test.body {
				t.Fatal("raw status or body changed across requests")
			}
			if len(body) > 0 {
				body[0] ^= 0xff
			}
			if string(failure.Body) != test.body {
				t.Fatal("later requests changed a retained error body")
			}
		})
	}
}

func TestDoWithHTTPErrorDecodeAndFailures(t *testing.T) {
	client := NewClientWithOptions("example-key", DefaultTimeout, "https://example.invalid")
	offline := errors.New("offline")
	client.Client.Transport = responseStatusTransport(func(req *http.Request) (*http.Response, error) {
		switch req.URL.Path {
		case "/ok":
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"value":5}`))}, nil
		case "/invalid":
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("{"))}, nil
		case "/partial":
			return &http.Response{StatusCode: 503, Body: io.NopCloser(io.MultiReader(strings.NewReader("partial"), brokenResponseBody{}))}, nil
		default:
			return nil, offline
		}
	})
	var out struct{ Value int }
	if err := client.DoWithHTTPError(http.MethodGet, "/ok", nil, &out); err != nil || out.Value != 5 {
		t.Fatalf("decoded = %#v, error = %v", out, err)
	}
	if err := client.DoWithHTTPError(http.MethodGet, "/invalid", nil, nil); err != nil {
		t.Fatalf("nil output should skip decoding: %v", err)
	}
	var syntax *json.SyntaxError
	if err := client.DoWithHTTPError(http.MethodGet, "/invalid", nil, &out); !errors.As(err, &syntax) {
		t.Fatalf("expected JSON syntax error, got %v", err)
	}
	for path, want := range map[string]error{"/partial": io.ErrUnexpectedEOF, "/offline": offline} {
		var failure *HTTPError
		err := client.DoWithHTTPError(http.MethodGet, path, nil, &out)
		if !errors.Is(err, want) || errors.As(err, &failure) {
			t.Fatalf("%s: expected %v, got %v", path, want, err)
		}
	}
}
