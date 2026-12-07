package tracking_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"testing"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/routing"
	"github.com/route4me/route4me-go-sdk/tracking"
)

func historyServer(want url.Values) (*tracking.Service, func()) {
	want.Set("api_key", "example-key")
	want.Set("route_id", "route-a")
	want.Set("format", "json")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/track/get_device_location.php" ||
			!reflect.DeepEqual(r.URL.Query(), want) {
			http.Error(w, "unexpected history request", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"data":[{"s":"12.5","lt":"40.25","lg":"-73.75","ts":"1700000100"}]}`)
	}))
	client := route4me.NewClientWithOptions("example-key", route4me.DefaultTimeout, server.URL)
	client.Client = server.Client()
	return &tracking.Service{Client: client}, server.Close
}

func ExampleService_GetDeviceLocationHistory() {
	service, done := historyServer(url.Values{})
	defer done()
	points, err := service.GetDeviceLocationHistory(&tracking.TrackingHistoryQuery{RouteID: "route-a"})
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, p := range points {
		fmt.Println(p.Latitude, p.Longitude, p.Speed)
	}
	// Output: 40.25 -73.75 12.5
}

func ExampleService_GetDeviceLocationHistory_timeRange() {
	service, done := historyServer(url.Values{
		"time_period": {"custom"}, "start_date": {"1700000000"}, "end_date": {"1700003600"},
	})
	defer done()
	points, err := service.GetDeviceLocationHistory(&tracking.TrackingHistoryQuery{
		RouteID: "route-a", TimePeriod: tracking.TimePeriodCustom,
		StartDate: 1700000000, EndDate: 1700003600,
	})
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, p := range points {
		fmt.Println(p.Timestamp, p.Latitude, p.Longitude)
	}
	// Output: 1700000100 40.25 -73.75
}

func ExampleService_GetDeviceLocationHistory_timePeriod() {
	service, done := historyServer(url.Values{"time_period": {"7days"}, "last_position": {"1"}})
	defer done()
	points, err := service.GetDeviceLocationHistory(&tracking.TrackingHistoryQuery{
		RouteID: "route-a", TimePeriod: tracking.TimePeriod7Days, LastPosition: true,
	})
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, p := range points {
		fmt.Println("Last position:", p.Latitude, p.Longitude)
	}
	// Output: Last position: 40.25 -73.75
}

func ExampleService_GetDeviceLocationHistory_fromDate() {
	service, done := historyServer(url.Values{"time_period": {"custom"}, "start_date": {"1700000000"}})
	defer done()
	points, err := service.GetDeviceLocationHistory(&tracking.TrackingHistoryQuery{
		RouteID: "route-a", TimePeriod: tracking.TimePeriodCustom, StartDate: 1700000000,
	})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("Positions:", len(points))
	// Output: Positions: 1
}

var historySpeedCases = []struct {
	name, json string
	want       float64
	fail       bool
}{
	{"Number", `{"s":12.5}`, 12.5, false},
	{"Quoted", `{"s":"12.5"}`, 12.5, false},
	{"QuotedZero", `{"s":"0"}`, 0, false},
	{"Exponent", `{"s":1.25e1}`, 12.5, false},
	{"Null", `{"s":null}`, 7, false},
	{"Absent", `{}`, 7, false},
	{"Malformed", `{"s":"unknown"}`, 7, true},
	{"QuotedOverflow", `{"s":"1e400"}`, 7, true},
	{"NumericOverflow", `{"s":1e400}`, 7, true},
}

func TestHistorySpeedRepresentations(t *testing.T) {
	for _, tc := range historySpeedCases {
		p := routing.TrackingHistory{Speed: 7}
		err := p.UnmarshalJSON([]byte(tc.json))
		if (err != nil) != tc.fail || p.Speed != tc.want {
			t.Errorf("decode %s: speed = %v, err = %v", tc.json, p.Speed, err)
		}
	}
}

// BenchmarkTrackingHistorySpeed decodes one speed-only object into a seeded
// receiver. BenchmarkTrackingHistoryResponse covers whole history lists.
func BenchmarkTrackingHistorySpeed(b *testing.B) {
	for _, tc := range historySpeedCases {
		b.Run(tc.name, func(b *testing.B) {
			payload := []byte(tc.json)
			var point routing.TrackingHistory
			var err error
			b.ReportAllocs()
			b.SetBytes(int64(len(payload)))
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				point = routing.TrackingHistory{Speed: 7}
				err = point.UnmarshalJSON(payload)
			}
			b.StopTimer()
			if (err != nil) != tc.fail || point.Speed != tc.want {
				b.Fatalf("decode %s: speed = %v, err = %v", tc.json, point.Speed, err)
			}
		})
	}
}
