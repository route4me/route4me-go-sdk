package geocoding

import (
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
)

func TestCalculateDistance(t *testing.T) {
	const start, end = " North + & 1/2 ", "Montréal?#%\nSouth"
	wantQuery := url.Values{"api_key": {"example + key"}, "start": {start}, "end": {end}}
	for _, tc := range []struct {
		name   string
		status int
		reply  string
	}{
		{"number", 200, "12.50\n"},
		{"diagnostic", 200, "unrecognized address"},
		{"binary", 200, "\xff\x00"},
		{"empty", 204, ""},
		{"error", 503, "service unavailable"},
		{"redirect", 302, "moved"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := NewServiceWithOptions("example + key", time.Second, "https://example.invalid/custom")
			body := &geocoderMethodBody{Reader: strings.NewReader(tc.reply)}
			calls := 0
			s.Client.Client.Transport = offlineGeocodingTransport(func(req *http.Request) (*http.Response, error) {
				calls++
				if req.Method != http.MethodGet || req.URL.Scheme != "https" || req.URL.Host != "example.invalid" ||
					req.URL.Path != "/custom/api/distance.php" || !reflect.DeepEqual(req.URL.Query(), wantQuery) || req.Body != nil {
					t.Fatal("unexpected distance request")
				}
				return &http.Response{StatusCode: tc.status, Header: http.Header{"Location": {"https://other.invalid/"}}, Body: body}, nil
			})
			reply, err := s.CalculateDistance(start, end)
			if calls != 1 || !body.closed || s.Client.Client.CheckRedirect != nil {
				t.Fatal("unexpected request count, open body or changed client redirect policy")
			}
			if tc.status < 300 {
				if err != nil || string(reply) != tc.reply {
					t.Fatalf("distance reply %q, err %v", reply, err)
				}
			} else {
				var failure *HTTPError
				if reply != nil || !errors.As(err, &failure) || !errors.Is(err, route4me.InvalidStatusCode) ||
					failure.StatusCode != tc.status || string(failure.Body) != tc.reply {
					t.Fatal("missing HTTP status or original error body")
				}
			}
		})
	}
}

func TestCalculateDistanceFailures(t *testing.T) {
	s := NewService("example-key")
	calls := 0
	s.Client.Client.Transport = offlineGeocodingTransport(func(*http.Request) (*http.Response, error) {
		calls++
		return nil, io.ErrClosedPipe
	})
	for _, pair := range [][2]string{{"", "end"}, {"start", ""}} {
		if _, err := s.CalculateDistance(pair[0], pair[1]); err == nil || calls != 0 {
			t.Fatal("invalid addresses reached transport")
		}
	}
	s.Client.APIKey = ""
	if _, err := s.CalculateDistance("a", "b"); err == nil || calls != 0 {
		t.Fatal("missing key reached transport")
	}
	s.Client.APIKey = "example-key"
	if _, err := s.CalculateDistance("a", "b"); !errors.Is(err, io.ErrClosedPipe) || strings.Contains(err.Error(), s.Client.APIKey) || calls != 1 {
		t.Fatal("transport error lost or request URL exposed")
	}
	body := &geocoderMethodBody{Reader: io.MultiReader(strings.NewReader("part"), geocoderMethodReadError{})}
	s.Client.Client.Transport = offlineGeocodingTransport(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Body: body}, nil
	})
	got, err := s.CalculateDistance("a", "b")
	if !errors.Is(err, io.ErrUnexpectedEOF) || string(got) != "part" || !body.closed {
		t.Fatal("partial reply or read error lost")
	}
}

func ExampleService_CalculateDistance() {
	s := NewService("example-key")
	// Supply a synthetic response for this offline example.
	s.Client.Client.Transport = offlineGeocodingTransport(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("12.50"))}, nil
	})
	reply, err := s.CalculateDistance("100 Example Street", "200 Example Avenue")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(string(reply))
	// Output: 12.50
}
