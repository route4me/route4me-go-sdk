package routing_test

import (
	"net/http"
	"strings"
	"testing"
)

func TestV5RouteDetailEnvelopeCompatibility(t *testing.T) {
	const envelopeError = "routing: expected a v5 route envelope object"
	const dataError = "routing: expected a route object in data"
	row := `{"route_destination_id":9007199254740993,"lat":0.0100,"extra":null}`
	large := `{"addresses":[` + strings.Repeat(row+",", 1023) + row + `]}`
	for _, tc := range []struct {
		body, data, failure string
	}{
		{" \n{ \"data\" : \t" + large + "\r\n } ", large, ""},
		{`{"data":[1],"DATA":{"a":1,"a":2}}`, `{"a":1,"a":2}`, ""},
		{`{"DATA":{"id":1},"data":null}`, "null", ""},
		{`{"future":{"data":false}}`, "", ""},
		{"{\"data\":{\"literal\":\"\xff\"}}", "{\"literal\":\"\xff\"}", ""},
		{"", "", envelopeError}, {"null", "", envelopeError}, {"[]", "", envelopeError}, {"true", "", envelopeError},
		{"\u00a0{}", "", envelopeError}, {`{"data":{}} {}`, "", envelopeError}, {`{"data":{"id":1}, "future":[}`, "", envelopeError},
		{`{"data":false}`, "", dataError}, {`{"data":"null"}`, "", dataError}, {`{"data":[]}`, "", dataError},
		{`{"data":1e100}`, "", dataError}, {`{"data":null,"DATA":true}`, "", dataError},
	} {
		service, fixture := newV5RouteFixture("", http.MethodGet, "/api/v5.0/routes/synthetic", "", tc.body, nil)
		got, err := service.GetRoute("synthetic")
		if fixture.calls != 1 || !fixture.body.closed {
			t.Fatal("expected one completed read")
		}
		if tc.failure != "" {
			if got != nil || err == nil || err.Error() != tc.failure {
				t.Fatalf("expected %q, got %v", tc.failure, err)
			}
			continue
		}
		if err != nil || got == nil || string(got.Raw) != tc.body || string(got.Data) != tc.data || (got.Data == nil) != (tc.data == "") {
			t.Fatalf("route envelope or nested data changed: %v", err)
		}
		if len(got.Data) > 0 {
			got.Data[0] = '!'
			if string(got.Raw) != tc.body {
				t.Fatal("nested data aliases raw envelope")
			}
		}
	}
}

func BenchmarkV5RouteDetailRead(b *testing.B) {
	for _, tc := range []struct {
		name string
		rows int
	}{{"OneStop", 1}, {"LargeRoute", 1024}} {
		row := `{"route_destination_id":9007199254740993,"lat":0.0100,"extra":null}`
		data := `{"addresses":[` + strings.Repeat(row+",", tc.rows-1) + row + `]}`
		body := `{"data":` + data + `,"meta":null}`
		b.Run(tc.name, func(b *testing.B) {
			service, fixture := newV5RouteFixture("", http.MethodGet, "/api/v5.0/routes/synthetic", "", body, nil)
			b.SetBytes(int64(len(body)))
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				fixture.calls = 0
				fixture.body.Reader = strings.NewReader(body)
				page, err := service.GetRoute("synthetic")
				if err != nil || len(page.Data) != len(data) {
					b.Fatal("unexpected route read", err)
				}
			}
		})
	}
}
