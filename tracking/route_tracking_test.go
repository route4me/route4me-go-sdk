package tracking_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/routing"
	"github.com/route4me/route4me-go-sdk/tracking"
	"github.com/route4me/route4me-go-sdk/utils"
)

type routeTrackingFixture struct {
	method, path  string
	fields        url.Values
	status        int
	response      string
	failure       error
	readFailure   error
	calls, closed int
}

func (f *routeTrackingFixture) RoundTrip(req *http.Request) (*http.Response, error) {
	f.calls++
	if f.calls != 1 || req.Method != f.method || req.URL.Scheme != "https" || req.URL.Host != "example.invalid" ||
		req.URL.Path != "/prefix"+f.path || req.URL.RawQuery != f.fields.Encode() || req.ContentLength != 0 || req.Body != nil ||
		req.Header.Get("Content-Type") != "application/json" || req.Header.Get("Accept") != "application/json" {
		return nil, errors.New("unexpected tracking request")
	}
	if f.failure != nil {
		return nil, f.failure
	}
	body := &routeTrackingBody{Reader: strings.NewReader(f.response), fixture: f}
	return &http.Response{StatusCode: f.status, Header: http.Header{"Location": {"https://redirect.invalid/"}}, Body: body}, nil
}

type routeTrackingBody struct {
	*strings.Reader
	fixture *routeTrackingFixture
}

func (body *routeTrackingBody) Read(p []byte) (int, error) {
	n, err := body.Reader.Read(p)
	if err == io.EOF && body.fixture.readFailure != nil {
		return n, body.fixture.readFailure
	}
	return n, err
}

func (body *routeTrackingBody) Close() error { body.fixture.closed++; return nil }

func (f *routeTrackingFixture) service() *tracking.Service {
	const key = "test +&"
	f.fields.Set("api_key", key)
	client := route4me.NewClientWithOptions(key, 4*time.Second, "https://example.invalid/prefix")
	client.Client.Transport = f
	return &tracking.Service{Client: client}
}

func routeTrackingPoint() *tracking.RouteTrackingPoint {
	return &tracking.RouteTrackingPoint{
		MemberID: 9007199254740993, RouteID: "route /+&", Course: 0, Speed: 1.125,
		Latitude: 0, Longitude: -0.0000012345, DeviceType: routing.AndroidPhone, DeviceGUID: "sample/車+",
	}
}

func trackingPostFixture(status int, response string) *routeTrackingFixture {
	return &routeTrackingFixture{method: http.MethodPost, path: "/track/set.php", fields: url.Values{
		"frm": {"JSON"}, "member_id": {"9007199254740993"}, "route_id": {"route /+&"}, "course": {"0"},
		"speed": {"1.125"}, "lat": {"0"}, "lng": {"-0.0000012345"}, "device_type": {"android_phone"}, "device_guid": {"sample/車+"},
	}, status: status, response: response}
}

func trackingGetFixture(span string, status int, response string) *routeTrackingFixture {
	return &routeTrackingFixture{method: http.MethodGet, path: "/get_device_location.php",
		fields: url.Values{"route_id": {"route /+&"}, "time_period": {span}}, status: status, response: response}
}

func TestRouteTrackingOperations(t *testing.T) {
	point := routeTrackingPoint()
	before := *point
	const ack = " \n" + `{"status":true,"future":9007199254740993}` + "\t"
	f := trackingPostFixture(200, ack)
	s := f.service()
	client := s.Client.Client
	body, err := s.CreateRouteTracking(point)
	if err != nil || string(body) != ack || !reflect.DeepEqual(before, *point) || f.calls != 1 || f.closed != 1 ||
		s.Client.Client != client || client.CheckRedirect != nil || client.Transport != f || client.Timeout != 4*time.Second {
		t.Fatalf("tracking submission failed: %v", err)
	}
	start, end := int64(-11), int64(0)
	for _, period := range []tracking.RouteTrackingPeriod{
		{Span: tracking.TimePeriod7Days}, {StartDate: &start, EndDate: &end},
		{Span: tracking.TimePeriodCustom, StartDate: &start, EndDate: &end},
	} {
		const response = "\t" + `{"data":[{"lt":"0.1234567890123456789","ts":9007199254740993}],"future":false}` + "\n"
		f := trackingGetFixture("7days", 200, response)
		if period.StartDate != nil {
			f.fields.Set("time_period", "custom")
			f.fields.Set("start_date", "-11")
			f.fields.Set("end_date", "0")
		}
		got, err := f.service().GetRouteTrackingHistory("route /+&", period)
		if err != nil || string(got) != response || f.calls != 1 || f.closed != 1 {
			t.Fatalf("route history failed: %v", err)
		}
	}
}

func TestRouteTrackingFailures(t *testing.T) {
	for _, status := range []int{301, 307, 403, 503} {
		for _, post := range []bool{false, true} {
			f := trackingGetFixture("today", status, "exact problem")
			if post {
				f = trackingPostFixture(status, "exact problem")
			}
			s := f.service()
			var got json.RawMessage
			var err error
			if post {
				got, err = s.CreateRouteTracking(routeTrackingPoint())
			} else {
				got, err = s.GetRouteTrackingHistory("route /+&", tracking.RouteTrackingPeriod{Span: tracking.TimePeriodToday})
			}
			var failure *tracking.RouteTrackingHTTPError
			if got != nil || !errors.As(err, &failure) || !errors.Is(err, route4me.InvalidStatusCode) ||
				failure.StatusCode != status || string(failure.Body) != "exact problem" || strings.Contains(err.Error(), "exact problem") ||
				f.calls != 1 || f.closed != 1 {
				t.Fatalf("HTTP %d failed: %v", status, err)
			}
		}
	}
	f := trackingPostFixture(200, `{"status":false,"reason":"test"}`)
	got, err := f.service().CreateRouteTracking(routeTrackingPoint())
	if !errors.Is(err, utils.ErrOperationFailed) || string(got) != f.response || f.closed != 1 {
		t.Fatalf("negative status = %s, %v", got, err)
	}
	for _, data := range []string{"{}", "null", `{"status":null}`, `{"status":"true"}`, `{"status":true} {}`} {
		f := trackingPostFixture(200, data)
		if got, err := f.service().CreateRouteTracking(routeTrackingPoint()); got != nil || err == nil || f.closed != 1 {
			t.Fatal("invalid tracking acknowledgment accepted")
		}
	}
	f = trackingGetFixture("today", 200, "[] {}")
	today := tracking.RouteTrackingPeriod{Span: tracking.TimePeriodToday}
	if got, err := f.service().GetRouteTrackingHistory("route /+&", today); got != nil || err == nil || f.closed != 1 {
		t.Fatal("invalid history accepted")
	}
	f = trackingGetFixture("today", 200, "{}")
	f.readFailure = io.ErrUnexpectedEOF
	if got, err := f.service().GetRouteTrackingHistory("route /+&", today); got != nil || !errors.Is(err, io.ErrUnexpectedEOF) || f.closed != 1 {
		t.Fatal("partial read error lost")
	}
	f = trackingPostFixture(200, "")
	f.failure = errors.New("test transport error")
	if got, err := f.service().CreateRouteTracking(routeTrackingPoint()); got != nil || !errors.Is(err, f.failure) || strings.Contains(err.Error(), "api_key") || f.calls != 1 {
		t.Fatal("transport failure changed or exposed request URL")
	}
}

func TestRouteTrackingValidation(t *testing.T) {
	f := trackingGetFixture("unused", 200, "[]")
	s := f.service()
	p := routeTrackingPoint()
	p.Speed = math.Inf(1)
	q := routeTrackingPoint()
	q.Latitude = math.NaN()
	for _, invalid := range []*tracking.RouteTrackingPoint{nil, {}, p, q} {
		if got, err := s.CreateRouteTracking(invalid); got != nil || err == nil {
			t.Fatal("invalid GPS accepted")
		}
	}
	zero := int64(0)
	for _, period := range []tracking.RouteTrackingPeriod{{}, {StartDate: &zero}, {EndDate: &zero},
		{Span: tracking.TimePeriodCustom}, {Span: tracking.TimePeriodToday, StartDate: &zero}} {
		if got, err := s.GetRouteTrackingHistory("route", period); got != nil || err == nil {
			t.Fatal("invalid range accepted")
		}
	}
	if got, err := s.GetRouteTrackingHistory("", tracking.RouteTrackingPeriod{Span: tracking.TimePeriodToday}); got != nil || err == nil || f.calls != 0 {
		t.Fatal("invalid input reached transport")
	}
}

func ExampleService_CreateRouteTracking() {
	s := trackingPostFixture(200, `{"status":true}`).service()
	ack, err := s.CreateRouteTracking(&tracking.RouteTrackingPoint{
		MemberID: 9007199254740993, RouteID: "route /+&", Speed: 1.125,
		Longitude: -0.0000012345, DeviceType: routing.AndroidPhone, DeviceGUID: "sample/車+",
	})
	if err != nil {
		panic(err)
	}
	fmt.Println(string(ack))
	// Output: {"status":true}
}

func ExampleService_GetRouteTrackingHistory() {
	s := trackingGetFixture("today", 200, `{"data":[]}`).service()
	data, err := s.GetRouteTrackingHistory("route /+&", tracking.RouteTrackingPeriod{Span: tracking.TimePeriodToday})
	if err != nil {
		panic(err)
	}
	fmt.Println(string(data))
	// Output: {"data":[]}
}
