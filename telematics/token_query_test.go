package telematics

import (
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestConnectionServiceAndGatewayTokenQueries(t *testing.T) {
	var allBytes [256]byte
	for i := range allBytes {
		allBytes[i] = byte(i)
	}
	for _, token := range []string{"", "example", "+ &/#%?=", "é東京", string(allBytes[:])} {
		want := (url.Values{"api_token": {token}}).Encode()
		calls := 0
		transport := vendorRequestTransport(func(r *http.Request) (*http.Response, error) {
			calls++
			if r.URL.RawQuery != want {
				t.Error("request query differs from url.Values.Encode")
			}
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("null")), Request: r}, nil
		})
		gateway := NewGatewayServiceWithOptions(token, 0, "https://example.invalid")
		gateway.Client.Transport = transport
		legacy := NewConnectionServiceWithOptions("separate-key", 0, "https://example.invalid")
		legacy.Client.Client.Transport = transport
		check := func(name string, err error) {
			t.Helper()
			if token == "" {
				if err == nil || calls != 0 {
					t.Errorf("%s accepted the empty token or reached transport", name)
				}
			} else if err != nil || calls != 1 {
				t.Errorf("%s failed or used %d requests", name, calls)
			}
			calls = 0
		}
		_, err := legacy.GetVendorsInfo(token)
		check("GetVendorsInfo", err)
		_, err = gateway.GetByToken("sample")
		check("GetByToken", err)
		_, err = gateway.GetVehicles("sample")
		check("GetVehicles", err)
		_, err = gateway.GetVehicleLocations("sample")
		check("GetVehicleLocations", err)
		_, err = gateway.ResyncVehicles("sample")
		check("ResyncVehicles", err)
	}
}

func BenchmarkAPITokenQuery(b *testing.B) {
	for _, tc := range []struct{ name, token string }{
		{"Plain", "example"}, {"Escaped", "synthetic +&/%東京"},
	} {
		want := (url.Values{"api_token": {tc.token}}).Encode()
		for _, impl := range []struct {
			name   string
			encode func(string) string
		}{
			{"Values", func(token string) string { return (url.Values{"api_token": {token}}).Encode() }},
			{"Direct", apiTokenQuery},
		} {
			b.Run(tc.name+"/"+impl.name, func(b *testing.B) {
				var got string
				b.ReportAllocs()
				for i := 0; i < b.N; i++ {
					got = impl.encode(tc.token)
				}
				b.StopTimer()
				if got != want {
					b.Fatal("encoded query changed")
				}
			})
		}
	}
}
