package tracking_test

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"strconv"
	"testing"
	"time"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/routing"
	"github.com/route4me/route4me-go-sdk/tracking"
)

const historyBenchmarkStart = 1700000000

// historyBenchmarkTransport returns a fresh readable body for each call using
// immutable fixture bytes. The measured paths include the SDK request handling,
// response allocation/read and this small transport overhead, but no network,
// server, fixture generation or client initialization.
type historyBenchmarkTransport struct {
	payload []byte
}

func (transport historyBenchmarkTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	if request.Body != nil {
		request.Body.Close()
	}
	return &http.Response{
		StatusCode:    http.StatusOK,
		ContentLength: int64(len(transport.payload)),
		Body:          io.NopCloser(bytes.NewReader(transport.payload)),
		Request:       request,
	}, nil
}

// historyBenchmarkPayload models the legacy device-history data envelope. API
// coordinates and timestamps are quoted; speed supports both numeric strings
// and numbers. Points are spaced 30 seconds apart with deterministic locations,
// speed, heading and readable timestamps. Fixture generation is never timed.
func historyBenchmarkPayload(points int) []byte {
	var body bytes.Buffer
	body.WriteString(`{"data":[`)
	for i := 0; i < points; i++ {
		if i != 0 {
			body.WriteByte(',')
		}
		speed := strconv.FormatFloat(5.5+float64(i%45), 'f', 1, 64)
		if i%2 == 0 {
			speed = strconv.Quote(speed)
		}
		timestamp := int64(historyBenchmarkStart + i*30)
		fmt.Fprintf(&body, `{"s":%s,"lt":"%.4f","lg":"%.4f","d":%d,"ts":"%d","ts_friendly":"%s"}`,
			speed, 40.7500+float64(i%100)/10000, -73.9900+float64(i%100)/10000,
			(i*15)%360, timestamp, time.Unix(timestamp, 0).UTC().Format("2006-01-02 15:04:05"))
	}
	body.WriteString(`]}`)
	return body.Bytes()
}

func newHistoryBenchmarkClient(payload []byte) *route4me.Client {
	client := route4me.NewClientWithOptions("example-key", route4me.DefaultTimeout, "https://example.invalid")
	client.Client.Transport = historyBenchmarkTransport{payload: payload}
	return client
}

// BenchmarkTrackingHistoryResponse compares raw bytes with the existing decoded
// service contract for the same response and query. Each iteration replaces the
// prior result; only the last result stays live through validation. These cases
// do not measure retained/peak heap, GC profiles, concurrent clients or transport
// latency. Future measurements must record the commit, Go version, GOOS/GOARCH,
// CPU and GOMAXPROCS and compare repeated samples on the same runner.
//
// Ordinary package tests compile this source without running benchmarks. Fixture
// setup, result validation and metadata reporting stay outside timed sections.
func BenchmarkTrackingHistoryResponse(b *testing.B) {
	for _, workload := range []struct {
		name   string
		points int
	}{
		{"Small8Points", 8},
		{"Large4096Points", 4096},
	} {
		b.StopTimer()
		payload := historyBenchmarkPayload(workload.points)
		query := &tracking.TrackingHistoryQuery{
			RouteID: "00000000000000000000000000000001", TimePeriod: tracking.TimePeriodCustom,
			StartDate: historyBenchmarkStart, EndDate: uint64(historyBenchmarkStart + (workload.points-1)*30),
		}
		b.Run(workload.name+"/RawBytes", func(b *testing.B) {
			b.StopTimer()
			client := newHistoryBenchmarkClient(payload)
			var result []byte
			var err error
			b.ReportAllocs()
			b.SetBytes(int64(len(payload)))
			b.ResetTimer()
			b.StartTimer()
			for i := 0; i < b.N; i++ {
				result, err = client.DoNoDecode(http.MethodGet, "/api/track/get_device_location.php", query)
				if err != nil {
					b.Fatal(err)
				}
			}
			b.StopTimer()
			if !bytes.Equal(result, payload) {
				b.Fatal("raw response bytes changed")
			}
			b.ReportMetric(float64(len(payload)), "response-bytes/op")
			b.ReportMetric(float64(workload.points), "points/op")
			runtime.KeepAlive(result)
		})
		b.Run(workload.name+"/DecodedHistory", func(b *testing.B) {
			b.StopTimer()
			service := &tracking.Service{Client: newHistoryBenchmarkClient(payload)}
			var result []routing.TrackingHistory
			var err error
			b.ReportAllocs()
			b.SetBytes(int64(len(payload)))
			b.ResetTimer()
			b.StartTimer()
			for i := 0; i < b.N; i++ {
				result, err = service.GetDeviceLocationHistory(query)
				if err != nil {
					b.Fatal(err)
				}
			}
			b.StopTimer()
			if len(result) != workload.points {
				b.Fatalf("decoded %d points, want %d", len(result), workload.points)
			}
			if result[0].Speed != 5.5 || result[1].Speed != 6.5 || result[0].Latitude != 40.75 || result[0].Longitude != -73.99 || result[0].Timestamp != historyBenchmarkStart || result[len(result)-1].Timestamp != query.EndDate {
				b.Fatal("decoded tracking values changed")
			}
			b.ReportMetric(float64(len(payload)), "response-bytes/op")
			b.ReportMetric(float64(workload.points), "points/op")
			runtime.KeepAlive(result)
		})
	}
}
