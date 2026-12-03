package vehicles_test

import (
	"encoding/json"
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
	"github.com/route4me/route4me-go-sdk/vehicles"
)

func ExampleV5Service_GetTrack() {
	// Use vehicles.NewV5Service(apiKey) for account requests. This example
	// replaces its transport with a strict in-memory fixture.
	service, _ := newV5VehicleFixture(http.MethodGet, "/van-1/track",
		url.Values{"start": []string{"2026-01-01"}, "end": []string{"2026-01-02"}}, "",
		`{"data":[{"vehicle_id":"van-1","route_id":"route-1","member_id":42,"lat":"40.7500","lng":"-73.9900","altitude":16.5,"speed":5.5,"timestamp":1767225600}]}`)
	start, end := "2026-01-01", "2026-01-02"
	points, err := service.GetTrack("van-1", &vehicles.VehicleTrackQuery{Start: &start, End: &end})
	if err != nil {
		fmt.Println("Vehicle track lookup failed:", err)
		return
	}
	for _, point := range points {
		fmt.Printf("%s: %s, %s at %s\n", point.VehicleID, point.Latitude, point.Longitude, point.Timestamp)
	}
	// Output: van-1: 40.7500, -73.9900 at 1767225600
}

func TestV5VehiclesTrackRequest(t *testing.T) {
	start, end, empty := "2026-01-01", "2026-01-02", ""
	escaped := "2026-01-01T00:00:00+00:00 &"
	for _, tc := range []struct {
		name  string
		query *vehicles.VehicleTrackQuery
		want  url.Values
	}{
		{"nil", nil, nil},
		{"defaults", &vehicles.VehicleTrackQuery{}, nil},
		{"start", &vehicles.VehicleTrackQuery{Start: &start}, url.Values{"start": []string{start}}},
		{"end", &vehicles.VehicleTrackQuery{End: &end}, url.Values{"end": []string{end}}},
		{"both", &vehicles.VehicleTrackQuery{Start: &start, End: &end}, url.Values{"start": []string{start}, "end": []string{end}}},
		{"explicit empty", &vehicles.VehicleTrackQuery{Start: &empty, End: &empty}, url.Values{"start": []string{""}, "end": []string{""}}},
		{"escaped filter", &vehicles.VehicleTrackQuery{Start: &escaped}, url.Values{"start": []string{escaped}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before, err := json.Marshal(tc.query)
			if err != nil {
				t.Fatal(err)
			}
			service, fixture := newV5VehicleFixture(http.MethodGet, "/van%2F1%20%3F%23/track", tc.want, "", `{"data":[]}`)
			client := service.Client.Client
			client.Timeout = 37 * time.Second
			points, err := service.GetTrack("van/1 ?#", tc.query)
			if err != nil || points == nil || len(points) != 0 || fixture.calls != 1 {
				t.Fatalf("GetTrack = %v, %v; calls = %d", points, err, fixture.calls)
			}
			after, err := json.Marshal(tc.query)
			if err != nil || string(before) != string(after) {
				t.Fatal("query changed")
			}
			if service.Client.Client != client || client.Transport != fixture || client.Timeout != 37*time.Second {
				t.Fatal("configured client, transport or timeout changed")
			}
		})
	}
	service, fixture := newV5VehicleFixture(http.MethodGet, "", nil, "", "")
	for _, id := range []string{"", ".", ".."} {
		if points, err := service.GetTrack(id, nil); err == nil || points != nil {
			t.Errorf("accepted invalid vehicle ID %q", id)
		}
	}
	if fixture.calls != 0 {
		t.Fatal("invalid IDs sent a request")
	}
}

func TestV5VehiclesTrackResponse(t *testing.T) {
	service, fixture := newV5VehicleFixture(http.MethodGet, "/van-1/track", nil, "",
		`{"data":[{"route_id":"route-1","vehicle_id":"van-1","member_id":9007199254740993,"lat":"40.750000000000001","lng":"-73.9900","altitude":16.5,"speed":0,"timestamp":"9223372036854775807"},{"member_id":"42","lat":40.5,"lng":-73.5,"altitude":null,"timestamp":1767225600}]}`)
	points, err := service.GetTrack("van-1", nil)
	if err != nil || len(points) != 2 || fixture.calls != 1 {
		t.Fatalf("track = %+v, %v; calls = %d", points, err, fixture.calls)
	}
	altitude, speed := 16.5, 0.0
	want := []vehicles.VehicleTrackPoint{
		{RouteID: "route-1", VehicleID: "van-1", MemberID: "9007199254740993", Latitude: "40.750000000000001", Longitude: "-73.9900", Altitude: &altitude, Speed: &speed, Timestamp: "9223372036854775807"},
		{MemberID: "42", Latitude: "40.5", Longitude: "-73.5", Timestamp: "1767225600"},
	}
	if !reflect.DeepEqual(points, want) {
		t.Fatalf("track fields = %+v, want %+v", points, want)
	}
	for _, response := range []string{`{"data":null}`, `{}`, `null`} {
		service, _ = newV5VehicleFixture(http.MethodGet, "/van-1/track", nil, "", response)
		if points, err = service.GetTrack("van-1", nil); err != nil || points != nil {
			t.Fatalf("absent track = %+v, %v", points, err)
		}
	}
}

func TestV5VehiclesTrackErrors(t *testing.T) {
	transportError := errors.New("synthetic vehicle track failure")
	for _, tc := range []struct {
		name        string
		status      int
		body        string
		readFailure bool
	}{
		{"transport", 0, "", false},
		{"HTTP", http.StatusNotAcceptable, `{"error":"synthetic invalid date"}`, false},
		{"HTML", http.StatusBadGateway, `<html>synthetic failure</html>`, false},
		{"created status", http.StatusCreated, `{"data":[]}`, false},
		{"no content", http.StatusNoContent, "", false},
		{"JSON", http.StatusOK, `{`, false},
		{"trailing JSON", http.StatusOK, `{"data":[]} {}`, false},
		{"wrong envelope", http.StatusOK, `[]`, false},
		{"wrong data", http.StatusOK, `{"data":{}}`, false},
		{"invalid number", http.StatusOK, `{"data":[{"lat":"invalid"}]}`, false},
		{"partial records", http.StatusOK, `{"data":[{"member_id":42},{"speed":"invalid"}]}`, false},
		{"read", http.StatusOK, "", true},
		{"HTTP read", http.StatusBadGateway, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service, fixture := newV5VehicleFixture(http.MethodGet, "/van-1/track", nil, "", tc.body)
			fixture.status = tc.status
			body := &v5VehicleObservedBody{reader: strings.NewReader(tc.body)}
			fixture.responseBody = body
			if tc.readFailure {
				body.reader = v5VehicleReadFailure{}
			}
			if tc.name == "transport" {
				fixture.transportErr = transportError
			}
			points, err := service.GetTrack("van-1", nil)
			if err == nil || points != nil || fixture.calls != 1 {
				t.Fatalf("track error result = %v, %v; calls = %d", points, err, fixture.calls)
			}
			if tc.name != "transport" && !body.closed {
				t.Fatal("response body was not closed")
			}
			switch {
			case tc.name == "transport":
				if !errors.Is(err, transportError) {
					t.Fatalf("transport error lost: %v", err)
				}
			case tc.readFailure:
				if !errors.Is(err, io.ErrUnexpectedEOF) {
					t.Fatalf("read error lost: %v", err)
				}
			case tc.status != http.StatusOK:
				var statusError *vehicles.HTTPError
				if !errors.Is(err, route4me.InvalidStatusCode) || !errors.As(err, &statusError) || statusError.StatusCode != tc.status || string(statusError.Body) != tc.body {
					t.Fatalf("HTTP status/body lost: %v", err)
				}
			case tc.name == "JSON" || tc.name == "trailing JSON":
				var syntaxError *json.SyntaxError
				if !errors.As(err, &syntaxError) {
					t.Fatalf("JSON error lost: %v", err)
				}
			}
		})
	}
}
