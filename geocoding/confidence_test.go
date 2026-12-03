package geocoding

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"reflect"
	"testing"
)

func TestGeocodingConfidenceRepresentations(t *testing.T) {
	const response = `[{"confidence":"high","lat":1},{"confidence":0,"lng":2},{"confidence":-1.20e-08},{"confidence":9007199254740993},{"confidence":"0"},{"confidence":null},{}]`
	for _, tc := range []struct {
		name      string
		addresses string
		call      func(*Service) ([]Geocoding, error)
	}{
		{"forward", "example", func(s *Service) ([]Geocoding, error) { return s.ForwardAddress("example") }},
		{"reverse", "1.500000,-2.500000", func(s *Service) ([]Geocoding, error) { return s.ReverseAddress(1.5, -2.5) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service := &Service{Client: offlineGeocodingClient(t, http.MethodPost, geocoderEndpoint, url.Values{"addresses": {tc.addresses}}, "{}", response)}
			points, err := tc.call(service)
			want := []Geocoding{{Confidence: "high", Lat: 1}, {Confidence: "0", Lng: 2}, {Confidence: "-1.20e-08"}, {Confidence: "9007199254740993"}, {Confidence: "0"}, {}, {}}
			if err != nil || !reflect.DeepEqual(points, want) {
				t.Fatalf("points = %+v, err = %v, want %+v", points, err, want)
			}
		})
	}
}

func TestGeocodingConfidenceCompatibility(t *testing.T) {
	for _, tc := range []struct {
		name     string
		response string
		want     []Geocoding
		wantErr  bool
	}{
		{"null response", "null", nil, false},
		{"empty response", "[]", []Geocoding{}, false},
		{"invalid confidence", `[{"confidence":true,"lat":1},{"confidence":"low","lng":2}]`, []Geocoding{{Lat: 1}, {Confidence: "low", Lng: 2}}, true},
		{"invalid field after number", `[{"confidence":0,"lat":"invalid"},{"confidence":"high","lng":2}]`, []Geocoding{{Confidence: "0"}, {Confidence: "high", Lng: 2}}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service := &Service{Client: offlineGeocodingClient(t, http.MethodPost, geocoderEndpoint, nil, "{}", tc.response)}
			points, err := service.ForwardAddress("")
			var fieldErr *json.UnmarshalTypeError
			if (err != nil) != tc.wantErr || (tc.wantErr && !errors.As(err, &fieldErr)) || !reflect.DeepEqual(points, tc.want) {
				t.Fatalf("points = %+v, err = %v, want %+v (type error: %v)", points, err, tc.want, tc.wantErr)
			}
		})
	}

	var extended struct {
		Geocoding
		Extra string `json:"extra"`
	}
	if err := json.Unmarshal([]byte(`{"confidence":"high","extra":"kept"}`), &extended); err != nil || extended.Confidence != "high" || extended.Extra != "kept" {
		t.Fatalf("embedded model = %+v, err = %v", extended, err)
	}
	encoded, err := json.Marshal(Geocoding{Confidence: "0"})
	var fields map[string]json.RawMessage
	if err != nil || json.Unmarshal(encoded, &fields) != nil || string(fields["confidence"]) != `"0"` {
		t.Fatalf("encoded confidence = %s, err = %v", encoded, err)
	}
}
