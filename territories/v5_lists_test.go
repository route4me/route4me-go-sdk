package territories_test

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
	"github.com/route4me/route4me-go-sdk/territories"
)

// v5AreaExample validates the complete request in memory and never delegates
// to a network transport. The custom base URL also exercises its path prefix.
func v5AreaExample(path string, query url.Values, response string) *territories.V5Service {
	query.Set("api_key", "example-key")
	query.Set("format", "json")
	service := territories.NewV5ServiceWithOptions("example-key", time.Second, "https://example.invalid/modules")
	service.Client.Client.Transport = exampleTransport(func(request *http.Request) (*http.Response, error) {
		if request.Body != nil {
			defer request.Body.Close()
			body, err := io.ReadAll(request.Body)
			if err != nil || len(body) != 0 {
				return nil, fmt.Errorf("unexpected v5 area GET body")
			}
		}
		if request.Method != http.MethodGet || request.URL.Scheme != "https" ||
			request.URL.Host != "example.invalid" || request.URL.Path != "/modules/api/v5.0/"+path ||
			!reflect.DeepEqual(request.URL.Query(), query) {
			return nil, fmt.Errorf("unexpected v5 area request")
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(response))}, nil
	})
	return service
}

func ExampleV5Service_GetAvoidanceZones() {
	service := v5AreaExample("avoidance", url.Values{
		"position_lat": {"38.123456789"}, "position_lng": {"-121.987654321"}, "distance": {"1500.25"},
	}, `{"results":[{"territory_id":"zone-1","territory_name":"Roadworks","territory":{"type":"circle","data":["38.123456789,-121.987654321","1500.25"]}}]}`)
	latitude, longitude, distance := 38.123456789, -121.987654321, 1500.25
	zones, err := service.GetAvoidanceZones(&territories.AvoidanceZoneQuery{
		Latitude: &latitude, Longitude: &longitude, Distance: &distance,
	})
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, zone := range zones {
		fmt.Println(zone.ID, zone.Name, zone.Territory.Type)
	}
	// Output: zone-1 Roadworks circle
}

func ExampleV5Service_GetTerritories() {
	service := v5AreaExample("territories", url.Values{
		"date": {"2026-01-01"}, "addresses": {"true"}, "orders": {"true"},
		"addresses_count": {"true"}, "orders_count": {"true"},
	}, `{"results":[{"territory_id":"area-1","territory_name":"North","addresses":[42,43],"orders":[44],"addresses_count":2,"orders_count":1}]}`)
	include := true
	areas, err := service.GetTerritories(&territories.TerritoryQuery{
		Date: "2026-01-01", Addresses: &include, Orders: &include,
		AddressesCount: &include, OrdersCount: &include,
	})
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, area := range areas {
		if area.AddressesCount == nil || area.OrdersCount == nil {
			fmt.Println(area.ID, area.Name, "counts unavailable")
			continue
		}
		fmt.Printf("%s %s: addresses=%s orders=%s\n", area.ID, area.Name, area.AddressesCount.String(), area.OrdersCount.String())
	}
	// Output: area-1 North: addresses=2 orders=1
}

func TestV5AreaConstructors(t *testing.T) {
	service := territories.NewV5Service("example-key")
	if service.Client.APIKey != "example-key" || service.Client.BaseURL != "https://wh.route4me.com/modules" ||
		service.Client.Client.Timeout != route4me.DefaultTimeout {
		t.Fatal("unexpected default v5 client settings")
	}
	service = territories.NewV5ServiceWithOptions("custom-key", 2*time.Second, "https://example.invalid/custom")
	if service.Client.APIKey != "custom-key" || service.Client.BaseURL != "https://example.invalid/custom" || service.Client.Client.Timeout != 2*time.Second {
		t.Fatal("custom v5 client settings were not retained")
	}
}

func TestV5AreaAvoidanceLists(t *testing.T) {
	latitude, longitude, distance, zero := 38.123456789, -121.987654321, 1234.56789, 0.0
	cases := []struct {
		name  string
		query *territories.AvoidanceZoneQuery
		want  url.Values
	}{
		{
			name:  "full precision",
			query: &territories.AvoidanceZoneQuery{Latitude: &latitude, Longitude: &longitude, Distance: &distance},
			want:  url.Values{"position_lat": {"38.123456789"}, "position_lng": {"-121.987654321"}, "distance": {"1234.56789"}},
		},
		{
			name:  "explicit zero",
			query: &territories.AvoidanceZoneQuery{Latitude: &zero, Longitude: &zero, Distance: &zero},
			want:  url.Values{"position_lat": {"0"}, "position_lng": {"0"}, "distance": {"0"}},
		},
		{name: "nil query", want: url.Values{}},
		{name: "omitted fields", query: &territories.AvoidanceZoneQuery{Distance: &distance}, want: url.Values{"distance": {"1234.56789"}}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			service := v5AreaExample("avoidance", test.want,
				`{"results":[{"territory_id":"zone-1","territory_name":"Roadworks","territory_color":"336699","member_id":9007199254740993,"territory":{"type":"circle","data":["38.123456789,-121.987654321","1500.25"]}}]}`)
			zones, err := service.GetAvoidanceZones(test.query)
			if err != nil || len(zones) != 1 {
				t.Fatalf("GetAvoidanceZones returned %d zones, error %v", len(zones), err)
			}
			zone := zones[0]
			if zone.ID != "zone-1" || zone.Name != "Roadworks" || zone.Color != "336699" || zone.MemberID.String() != "9007199254740993" ||
				zone.Territory.Type != territories.Circle || !reflect.DeepEqual(zone.Territory.Data, []string{"38.123456789,-121.987654321", "1500.25"}) {
				t.Errorf("unexpected avoidance zone: %#v", zone)
			}
		})
	}
	service := v5AreaExample("avoidance", url.Values{}, `{"results":[]}`)
	zones, err := service.GetAvoidanceZones(nil)
	if err != nil || len(zones) != 0 {
		t.Fatalf("empty avoidance list returned %d zones, error %v", len(zones), err)
	}
}

func TestV5AreaTerritoryLists(t *testing.T) {
	latitude, longitude, zero := 38.123456789, -121.987654321, 0.0
	yes, no := true, false
	cases := []struct {
		name  string
		query *territories.TerritoryQuery
		want  url.Values
	}{
		{
			name: "full query",
			query: &territories.TerritoryQuery{
				Latitude: &latitude, Longitude: &longitude, Date: "2026-01-01",
				ScheduledStart: "2026-01-01 08:30:00", ScheduledEnd: "2026-01-01 17:45:00",
				Addresses: &yes, Orders: &no, AddressesCount: &no, OrdersCount: &yes,
			},
			want: url.Values{
				"lat": {"38.123456789"}, "lng": {"-121.987654321"}, "date": {"2026-01-01"},
				"scheduled_start": {"2026-01-01 08:30:00"}, "scheduled_end": {"2026-01-01 17:45:00"},
				"addresses": {"true"}, "orders": {"false"}, "addresses_count": {"false"}, "orders_count": {"true"},
			},
		},
		{
			name:  "zero and false",
			query: &territories.TerritoryQuery{Latitude: &zero, Longitude: &zero, Addresses: &no, Orders: &no, AddressesCount: &no, OrdersCount: &no},
			want:  url.Values{"lat": {"0"}, "lng": {"0"}, "addresses": {"false"}, "orders": {"false"}, "addresses_count": {"false"}, "orders_count": {"false"}},
		},
		{name: "nil query", want: url.Values{}},
		{name: "omitted fields", query: &territories.TerritoryQuery{OrdersCount: &yes}, want: url.Values{"orders_count": {"true"}}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			service := v5AreaExample("territories", test.want,
				`{"results":[{"territory_id":"area-1","territory_name":"North","territory_color":"336699","member_id":"42","territory":{"type":"poly","data":["1,2","3,4","5,6"]},"addresses":[9007199254740993,"43"],"orders":[9007199254740995],"addresses_count":2,"orders_count":0}]}`)
			areas, err := service.GetTerritories(test.query)
			if err != nil || len(areas) != 1 {
				t.Fatalf("GetTerritories returned %d territories, error %v", len(areas), err)
			}
			area := areas[0]
			if area.ID != "area-1" || area.Name != "North" || area.Color != "336699" || area.MemberID.String() != "42" ||
				area.Territory.Type != territories.Polygonal || !reflect.DeepEqual(area.Territory.Data, []string{"1,2", "3,4", "5,6"}) {
				t.Errorf("unexpected territory fields: %#v", area)
			}
			if !reflect.DeepEqual(area.Addresses, []json.Number{"9007199254740993", "43"}) || !reflect.DeepEqual(area.Orders, []json.Number{"9007199254740995"}) {
				t.Errorf("IDs lost precision: addresses=%v orders=%v", area.Addresses, area.Orders)
			}
			if area.AddressesCount == nil || area.AddressesCount.String() != "2" || area.OrdersCount == nil || area.OrdersCount.String() != "0" {
				t.Errorf("counts were not preserved: addresses=%v orders=%v", area.AddressesCount, area.OrdersCount)
			}
		})
	}
	service := v5AreaExample("territories", url.Values{}, `{"results":[{"territory_id":"area-2","addresses_count":null}]}`)
	areas, err := service.GetTerritories(nil)
	if err != nil || len(areas) != 1 {
		t.Fatalf("optional fields returned %d territories, error %v", len(areas), err)
	}
	if areas[0].AddressesCount != nil || areas[0].OrdersCount != nil || len(areas[0].Addresses) != 0 || len(areas[0].Orders) != 0 {
		t.Error("absent or null counts and IDs were not preserved")
	}
	service = v5AreaExample("territories", url.Values{}, `{"results":[]}`)
	areas, err = service.GetTerritories(nil)
	if err != nil || len(areas) != 0 {
		t.Fatalf("empty territory list returned %d territories, error %v", len(areas), err)
	}
}

type v5AreaReadError struct{}

func (v5AreaReadError) Read([]byte) (int, error) {
	return 0, io.ErrUnexpectedEOF
}

func TestV5AreaErrors(t *testing.T) {
	transportError := errors.New("synthetic transport error")
	operations := []struct {
		name string
		path string
		call func(*territories.V5Service) error
	}{
		{"avoidance", "avoidance", func(service *territories.V5Service) error {
			_, err := service.GetAvoidanceZones(nil)
			return err
		}},
		{"territories", "territories", func(service *territories.V5Service) error {
			_, err := service.GetTerritories(nil)
			return err
		}},
	}
	cases := []struct {
		name      string
		status    int
		body      string
		transport error
		readError bool
		want      error
		message   string
	}{
		{name: "transport", transport: transportError, want: transportError},
		{name: "body read", status: http.StatusOK, readError: true, want: io.ErrUnexpectedEOF},
		{name: "HTTP", status: http.StatusBadGateway, body: "gateway failed", want: route4me.InvalidStatusCode},
		{name: "API", status: http.StatusBadRequest, body: `{"errors":["invalid area query"]}`, message: "invalid area query"},
		{name: "malformed JSON", status: http.StatusOK, body: "{"},
	}
	for _, operation := range operations {
		for _, test := range cases {
			t.Run(operation.name+"/"+test.name, func(t *testing.T) {
				service := territories.NewV5ServiceWithOptions("example-key", time.Second, "https://example.invalid/modules")
				service.Client.Client.Transport = exampleTransport(func(request *http.Request) (*http.Response, error) {
					wantQuery := url.Values{"api_key": {"example-key"}, "format": {"json"}}
					if request.Method != http.MethodGet || request.URL.Host != "example.invalid" || request.URL.Path != "/modules/api/v5.0/"+operation.path || !reflect.DeepEqual(request.URL.Query(), wantQuery) {
						t.Fatal("unexpected v5 area error-path request")
					}
					if test.transport != nil {
						return nil, test.transport
					}
					var reader io.Reader = strings.NewReader(test.body)
					if test.readError {
						reader = v5AreaReadError{}
					}
					return &http.Response{StatusCode: test.status, Body: io.NopCloser(reader)}, nil
				})
				err := operation.call(service)
				if err == nil {
					t.Fatal("expected an error")
				}
				if test.want != nil && !errors.Is(err, test.want) {
					t.Errorf("error = %v, want %v", err, test.want)
				}
				if test.message != "" && err.Error() != test.message {
					t.Errorf("API error = %v, want %q", err, test.message)
				}
			})
		}
	}
}
