package route4me_test

import (
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/routing"
	"github.com/route4me/route4me-go-sdk/users"
)

func TestSingleKeyServiceQueries(t *testing.T) {
	var allBytes [256]byte
	for i := range allBytes {
		allBytes[i] = byte(i)
	}
	for _, tc := range []struct {
		name        string
		requiresKey bool
		call        func(*route4me.Client) error
	}{
		{"destination columns", false, func(c *route4me.Client) error {
			_, err := (&routing.V5Service{Client: c}).EditDestinationColumns("sample", []string{"alias"})
			return err
		}},
		{"stop status", false, func(c *route4me.Client) error {
			_, err := (&routing.RouteStatusService{Client: c}).SetStopStatus([]int64{1}, "Completed")
			return err
		}},
		{"driver list", false, func(c *route4me.Client) error {
			_, err := (&users.Service{Client: c}).GetDrivers()
			return err
		}},
		{"OA account setting", true, func(c *route4me.Client) error {
			_, err := (&users.OAService{Client: c}).SetParticipantActive("sample", false)
			return err
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, key := range []string{"", "example", "a+b &/%?=#", "é東京", string(allBytes[:])} {
				client := route4me.NewClientWithOptions(key, 0, "https://example.invalid")
				calls := 0
				client.Client.Transport = optionalQueryTransport(func(r *http.Request) (*http.Response, error) {
					calls++
					if r.Body != nil {
						r.Body.Close()
					}
					if r.URL.RawQuery != (url.Values{"api_key": {key}}).Encode() {
						t.Error("query differs from url.Values.Encode")
					}
					return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"order":[],"status":true}`)), Request: r}, nil
				})
				err := tc.call(client)
				if key == "" && tc.requiresKey {
					if err == nil || calls != 0 {
						t.Fatal("empty OA key should be rejected before transport")
					}
				} else if err != nil || calls != 1 {
					t.Fatalf("request failed: %v (calls %d)", err, calls)
				}
			}
		})
	}
}

// Compare just the one-key encoding step. Public request paths are verified above.
func BenchmarkSingleKeyRequestQuery(b *testing.B) {
	for _, tc := range []struct {
		name string
		key  string
	}{{"Empty", ""}, {"Plain", "example"}, {"Escaped", "example +&/%東京"}} {
		for _, encoder := range []struct {
			name   string
			encode func(string) string
		}{
			{"Values", func(key string) string { return (url.Values{"api_key": {key}}).Encode() }},
			{"Direct", func(key string) string { return "api_key=" + url.QueryEscape(key) }},
		} {
			b.Run(tc.name+"/"+encoder.name, func(b *testing.B) {
				var got string
				b.ReportAllocs()
				for i := 0; i < b.N; i++ {
					got = encoder.encode(tc.key)
				}
				b.StopTimer()
				if got != (url.Values{"api_key": {tc.key}}).Encode() {
					b.Fatal("unexpected one-key encoding")
				}
			})
		}
	}
}
