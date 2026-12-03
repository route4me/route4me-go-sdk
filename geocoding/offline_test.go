package geocoding

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/route4me/route4me-go-sdk"
)

type offlineGeocodingTransport func(*http.Request) (*http.Response, error)

func (f offlineGeocodingTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}

func offlineGeocodingClient(t *testing.T, method, path string, query url.Values, wantBody, response string) *route4me.Client {
	t.Helper()
	wantQuery := url.Values{"api_key": {"example-key"}, "format": {"json"}}
	for name, values := range query {
		wantQuery[name] = values
	}
	client := route4me.NewClientWithOptions("example-key", time.Second, "https://example.invalid")
	client.Client.Transport = offlineGeocodingTransport(func(request *http.Request) (*http.Response, error) {
		if request.Method != method || request.URL.Scheme != "https" || request.URL.Host != "example.invalid" || request.URL.EscapedPath() != path || !reflect.DeepEqual(request.URL.Query(), wantQuery) {
			t.Error("unexpected geocoding request method, URL or query")
		}
		var body []byte
		if request.Body != nil {
			defer request.Body.Close()
			var err error
			body, err = io.ReadAll(request.Body)
			if err != nil {
				t.Fatal(err)
			}
		}
		if strings.TrimSpace(string(body)) != wantBody || request.ContentLength != int64(len(body)) {
			t.Errorf("request body = %q, want %q", body, wantBody)
		}
		contentType := "application/json"
		if method == http.MethodGet {
			contentType = ""
		}
		if request.Header.Get("Content-Type") != contentType {
			t.Errorf("Content-Type = %q", request.Header.Get("Content-Type"))
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(response))}, nil
	})
	return client
}

func TestGeocodingSingleJSONFormat(t *testing.T) {
	for _, tc := range []struct {
		name      string
		addresses string
		call      func(*Service) ([]Geocoding, error)
	}{
		{"forward escaping", "North + South & West?\nSecond address", func(s *Service) ([]Geocoding, error) {
			return s.ForwardAddress("North + South & West?\nSecond address")
		}},
		{"empty forward", "", func(s *Service) ([]Geocoding, error) { return s.ForwardAddress("") }},
		{"reverse precision", "38.123457,-121.987654", func(s *Service) ([]Geocoding, error) { return s.ReverseAddress(38.123456789, -121.987654321) }},
		{"reverse zero", "0.000000,0.000000", func(s *Service) ([]Geocoding, error) { return s.ReverseAddress(0, 0) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			query := url.Values{}
			if tc.addresses != "" {
				query.Set("addresses", tc.addresses)
			}
			service := &Service{Client: offlineGeocodingClient(t, http.MethodPost, geocoderEndpoint, query, "{}", `[{"lat":38.123456789,"lng":-121.987654321,"confidence":"high"}]`)}
			points, err := tc.call(service)
			if err != nil || len(points) != 1 || points[0].Lat != 38.123456789 || points[0].Lng != -121.987654321 || points[0].Confidence != "high" {
				t.Fatalf("geocoding response = %v, %v", points, err)
			}
		})
	}
}

func TestGeocodingLegacyBulkWire(t *testing.T) {
	for _, tc := range []struct {
		name string
		rows []Row
		body string
	}{
		{"nil rows", nil, `{"rows":null}`},
		{"empty rows", []Row{}, `{"rows":[]}`},
		{"row fields", []Row{{Address: "101 Example Street", Website: "https://example.invalid"}}, `{"rows":[{"address":"101 Example Street","email":"","first_name":"","last_name":"","phone":"","username":"","web-site":"https://example.invalid"}]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service := &Service{Client: offlineGeocodingClient(t, http.MethodPost, bulkGeocodingEndpoint, nil, tc.body,
				`{"optimization_problem_id":"example-optimization","address_count":1,"status":true}`)}
			result, err := service.ForwardBulk(tc.rows)
			if err != nil || !result.Status || result.AddressCount != 1 || result.OptimizationProblemID != "example-optimization" {
				t.Fatalf("legacy bulk response = %+v, %v", result, err)
			}
		})
	}
}

func TestRapidOfflineVerifiedPaths(t *testing.T) {
	for _, tc := range []struct {
		name string
		path string
		call func(*RapidService) ([]Address, error)
	}{
		{"all", "/street_data/", func(s *RapidService) ([]Address, error) { return s.GetAddresses() }},
		{"limited", "/street_data/5/2/", func(s *RapidService) ([]Address, error) { return s.GetLimitedAddresses(2, 5) }},
		{"zero pagination", "/street_data/0/0/", func(s *RapidService) ([]Address, error) { return s.GetLimitedAddresses(0, 0) }},
		{"limited zipcode", "/street_data/zipcode/00601/5/2/", func(s *RapidService) ([]Address, error) { return s.GetLimitedAddressesByZipcode("00601", 2, 5) }},
		{"house", "/street_data/service/00601/17/", func(s *RapidService) ([]Address, error) { return s.GetAddressesByZipcodeAndHousenumber("00601", 17) }},
		{"limited house", "/street_data/service/00601/17/5/2/", func(s *RapidService) ([]Address, error) {
			return s.GetLimitedAddressesByZipcodeAndHousenumber("00601", 17, 2, 5)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service := &RapidService{client: offlineGeocodingClient(t, http.MethodGet, tc.path, nil, "", `[{"zipcode":"00601","street_name":"EXAMPLE STREET"}]`)}
			addresses, err := tc.call(service)
			if err != nil || len(addresses) != 1 || addresses[0].ZipCode != "00601" || addresses[0].Name != "EXAMPLE STREET" {
				t.Fatalf("rapid addresses = %v, %v", addresses, err)
			}
		})
	}
}

type offlineGeocodingBrokenBody struct{}

func (offlineGeocodingBrokenBody) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestGeocodingOfflineErrors(t *testing.T) {
	for _, operation := range []struct {
		name string
		call func(*route4me.Client) error
	}{
		{"forward", func(client *route4me.Client) error {
			_, err := (&Service{Client: client}).ForwardAddress("example")
			return err
		}},
		{"reverse", func(client *route4me.Client) error {
			_, err := (&Service{Client: client}).ReverseAddress(0, 0)
			return err
		}},
		{"legacy bulk", func(client *route4me.Client) error { _, err := (&Service{Client: client}).ForwardBulk(nil); return err }},
		{"rapid", func(client *route4me.Client) error {
			_, err := (&RapidService{client: client}).GetAddresses()
			return err
		}},
	} {
		t.Run(operation.name, func(t *testing.T) {
			failure := errors.New("synthetic transport failure")
			client := route4me.NewClientWithOptions("example-key", time.Second, "https://example.invalid")
			client.Client.Transport = offlineGeocodingTransport(func(*http.Request) (*http.Response, error) { return nil, failure })
			if err := operation.call(client); !errors.Is(err, failure) {
				t.Fatalf("transport error changed: %v", err)
			}
			client.Client.Transport = offlineGeocodingTransport(func(*http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: 200, Body: io.NopCloser(offlineGeocodingBrokenBody{})}, nil
			})
			if err := operation.call(client); !errors.Is(err, io.ErrUnexpectedEOF) {
				t.Fatalf("read error changed: %v", err)
			}
			for _, tc := range []struct {
				status int
				body   string
				want   string
			}{
				{400, `{"errors":["synthetic rejection"]}`, "synthetic rejection"},
				{503, "unavailable", route4me.InvalidStatusCode.Error()},
				{200, "{", ""},
			} {
				client.Client.Transport = offlineGeocodingTransport(func(*http.Request) (*http.Response, error) {
					return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
				})
				if err := operation.call(client); err == nil || (tc.want != "" && err.Error() != tc.want) {
					t.Fatalf("HTTP/JSON error = %v, want %q", err, tc.want)
				}
			}
		})
	}
}
