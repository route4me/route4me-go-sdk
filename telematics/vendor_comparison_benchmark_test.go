package telematics

import (
	"fmt"
	"io/ioutil"
	"net/http"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// previousVendorIDsCSV retains the former conversion solely as a benchmark
// reference. It is not used by the service.
func previousVendorIDsCSV(vendors []int) string {
	ids := make([]string, len(vendors))
	for i, vendor := range vendors {
		ids[i] = strconv.Itoa(vendor)
	}
	return strings.Join(ids, ",")
}

// BenchmarkVendorComparison separates CSV conversion from the complete service
// call with a synthetic in-memory response. Fixtures, client setup and final
// validation are outside timed sections. CSV bytes/op refers to the unescaped
// parameter, not the full URL. The service case includes request encoding,
// response decoding and fixture transport overhead, but no network activity.
//
// Ordinary hosted tests only compile these benchmarks. Future measurements must
// record the commit, Go version, GOOS/GOARCH, CPU and GOMAXPROCS and compare
// repeated samples on the same runner before making a performance claim.
func BenchmarkVendorComparison(b *testing.B) {
	for _, size := range []int{0, 1, 2, 16, 128, 4096} {
		for _, large := range []bool{false, true} {
			b.StopTimer()
			ids := make([]int, size)
			label := "SmallIDs"
			for i := range ids {
				ids[i] = i % 100
				if large {
					ids[i] += 1000000000
					if i%2 != 0 {
						ids[i] = -ids[i]
					}
				}
			}
			if large {
				label = "LargeSignedIDs"
			}
			expected := previousVendorIDsCSV(ids)
			prefix := fmt.Sprintf("%s/%d", label, size)
			for _, conversion := range []struct {
				name string
				call func([]int) string
			}{
				{"PreviousCSV", previousVendorIDsCSV},
				{"DirectCSV", vendorIDsCSV},
			} {
				b.Run(prefix+"/"+conversion.name, func(b *testing.B) {
					b.StopTimer()
					var result string
					b.ReportAllocs()
					b.SetBytes(int64(len(expected)))
					b.ResetTimer()
					b.StartTimer()
					for i := 0; i < b.N; i++ {
						result = conversion.call(ids)
					}
					b.StopTimer()
					if result != expected {
						b.Fatal("vendor CSV changed")
					}
					b.ReportMetric(float64(size), "IDs/op")
					b.ReportMetric(float64(len(expected)), "CSV-bytes/op")
					runtime.KeepAlive(result)
				})
			}
			b.Run(prefix+"/Service", func(b *testing.B) {
				b.StopTimer()
				service := NewTelematicsServiceWithOptions("example-key", time.Second, "https://example.invalid")
				var lastRequest *http.Request
				service.client.Client.Transport = vendorRequestTransport(func(request *http.Request) (*http.Response, error) {
					lastRequest = request
					return &http.Response{
						StatusCode: http.StatusOK,
						Body:       ioutil.NopCloser(strings.NewReader(`{"vendors":[]}`)),
						Request:    request,
					}, nil
				})
				var result []Vendor
				var err error
				b.ReportAllocs()
				b.SetBytes(int64(len(expected)))
				b.ResetTimer()
				b.StartTimer()
				for i := 0; i < b.N; i++ {
					result, err = service.CompareVendors(ids...)
					if err != nil {
						b.Fatal(err)
					}
				}
				b.StopTimer()
				if len(result) != 0 || lastRequest == nil || lastRequest.URL.Query().Get("vendors") != expected {
					b.Fatal("vendor comparison request or response changed")
				}
				b.ReportMetric(float64(size), "IDs/op")
				b.ReportMetric(float64(len(expected)), "CSV-bytes/op")
				runtime.KeepAlive(result)
			})
		}
	}
}
