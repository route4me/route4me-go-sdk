package route4me_test

import (
	"flag"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/addressbook"
	"github.com/route4me/route4me-go-sdk/routing"
	"github.com/route4me/route4me-go-sdk/utils"
)

// Consume the serialized request in memory and return a fixed, empty response.
// This includes the client request path without network or server variability.
type parameterBenchmarkTransport struct{}

func (parameterBenchmarkTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Body != nil {
		defer r.Body.Close()
		if _, err := io.Copy(io.Discard, r.Body); err != nil {
			return nil, err
		}
	}
	return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}, nil
}

func BenchmarkParameterEncoding(b *testing.B) {
	utcOffset := 0
	for _, tc := range []struct {
		name   string
		tag    string
		method string
		input  interface{}
		fields int
	}{
		{"SparseQuery", "http", http.MethodGet, &addressbook.Query{Query: "north & west"}, 1},
		{"DenseQuery", "http", http.MethodGet, &addressbook.Query{
			AddressID: "addr-1,addr-2", Limit: 50, Offset: 100, Start: 1,
			Query: "north & west", Fields: "address_id,address", Display: "all",
		}, 7},
		{"ExplicitZero", "http", http.MethodGet, &routing.HybridOptimizationParameters{
			TargetDateString: "2026-01-01", TimezoneOffsetMinutes: &utcOffset,
		}, 2},
		{"SparseForm", "form", http.MethodPost, &routing.MergeRequest{RouteIDs: "one,two"}, 1},
		{"DenseForm", "form", http.MethodPost, &routing.MergeRequest{
			RouteIDs: "one,two", DepotAddress: "Example depot", RemoveOrigin: true,
			DepotLatitude: 38.25, DepotLongitude: -121.5,
		}, 5},
	} {
		b.Run(tc.name+"/StructToURLValues", func(b *testing.B) {
			b.ReportAllocs()
			var values url.Values
			for i := 0; i < b.N; i++ {
				values = utils.StructToURLValues(tc.tag, tc.input)
			}
			b.StopTimer()
			if len(values) != tc.fields {
				b.Fatalf("got %d encoded fields, want %d", len(values), tc.fields)
			}
		})
		b.Run(tc.name+"/OfflineClient", func(b *testing.B) {
			client := route4me.NewClientWithOptions("example-key", route4me.DefaultTimeout, "https://example.invalid")
			client.Client.Transport = parameterBenchmarkTransport{}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if _, err := client.DoNoDecode(tc.method, "/parameters", tc.input); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// Field names distinguish the Go types without changing the layout, tags or
// values seen by the encoder. Construct and retain all inputs outside timing.
func parameterTypeInputs(tag string, count int) []interface{} {
	inputs := make([]interface{}, count)
	zero := 0
	for i := range inputs {
		fields := []reflect.StructField{
			{Name: "Search" + strconv.Itoa(i), Type: reflect.TypeOf(""), Tag: reflect.StructTag(tag + `:"search"`)},
			{Name: "Offset", Type: reflect.TypeOf(&zero), Tag: reflect.StructTag(tag + `:"offset"`)},
			{Name: "Unused", Type: reflect.TypeOf(""), Tag: reflect.StructTag(tag + `:"unused"`)},
		}
		input := reflect.New(reflect.StructOf(fields))
		input.Elem().Field(0).SetString("north & west")
		input.Elem().Field(1).Set(reflect.ValueOf(&zero))
		inputs[i] = input.Interface()
	}
	return inputs
}

var parameterWireCases = []struct {
	tag    string
	method string
}{
	{"http", http.MethodGet},
	{"form", http.MethodPost},
}

// BenchmarkParameterTypeDiversity cycles through a fixed set of types on each
// path. This measures repeated encoding with stable type sets. Compare the
// first complete pass with a primed pass using BenchmarkParameterFirstUse.
func BenchmarkParameterTypeDiversity(b *testing.B) {
	for _, tc := range parameterWireCases {
		for _, count := range []int{1, 16, 256} {
			inputs := parameterTypeInputs(tc.tag, count)
			name := tc.tag + "/Types" + strconv.Itoa(count)
			b.Run(name+"/Encoder", func(b *testing.B) {
				var last url.Values
				b.ReportAllocs()
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					last = utils.StructToURLValues(tc.tag, inputs[i%count])
				}
				b.StopTimer()
				if !reflect.DeepEqual(last, url.Values{"search": {"north & west"}, "offset": {"0"}}) {
					b.Fatal("encoded parameters changed")
				}
			})
			b.Run(name+"/OfflineClient", func(b *testing.B) {
				client := route4me.NewClientWithOptions("example-key", 0, "https://example.invalid")
				client.Client.Transport = parameterBenchmarkTransport{}
				b.ReportAllocs()
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					if _, err := client.DoNoDecode(tc.method, "/parameters", inputs[i%count]); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}

// A nil client selects the field encoder. Each pass visits every type once.
func parameterTypePass(t testing.TB, tag, method string, inputs []interface{}, client *route4me.Client) url.Values {
	if client == nil {
		var last url.Values
		for _, input := range inputs {
			last = utils.StructToURLValues(tag, input)
		}
		return last
	}
	for _, input := range inputs {
		if _, err := client.DoNoDecode(method, "/parameters", input); err != nil {
			t.Fatal(err)
		}
	}
	return nil
}

// BenchmarkParameterFirstUse measures one full pass over 256 distinct types.
// Both cases prepare the types before timing. Primed also encodes the same set
// once before timing, using the same client for both passes on the client path.
// FirstUse starts with the parameter encoding path untouched in a fresh process.
// The client path includes the first use of the in-memory HTTP request stack.
//
// Run each sample in its own process with exactly one selected case, for example:
//
//	go test -run '^$' -bench '^BenchmarkParameterFirstUse/http/Encoder/FirstUse$' -benchtime=1x -count=1 .
//
// Repeat that invocation with Primed in place of FirstUse. Choose http or form,
// and Encoder or OfflineClient. Timings and allocations are per 256-type pass.
func BenchmarkParameterFirstUse(b *testing.B) {
	for _, tc := range parameterWireCases {
		for _, path := range []string{"Encoder", "OfflineClient"} {
			for _, state := range []string{"FirstUse", "Primed"} {
				b.Run(tc.tag+"/"+path+"/"+state, func(b *testing.B) {
					if flag.Lookup("test.bench").Value.String() != "^"+b.Name()+"$" ||
						flag.Lookup("test.run").Value.String() != "^$" ||
						flag.Lookup("test.benchtime").Value.String() != "1x" ||
						flag.Lookup("test.count").Value.String() != "1" ||
						strings.Contains(flag.Lookup("test.cpu").Value.String(), ",") {
						b.Skip("select one case in a fresh process as documented in BenchmarkParameterFirstUse")
					}
					inputs := parameterTypeInputs(tc.tag, 256)
					var client *route4me.Client
					if path == "OfflineClient" {
						client = route4me.NewClientWithOptions("example-key", 0, "https://example.invalid")
						client.Client.Transport = parameterBenchmarkTransport{}
					}
					if state == "Primed" {
						parameterTypePass(b, tc.tag, tc.method, inputs, client)
					}
					b.ReportAllocs()
					b.ResetTimer()
					last := parameterTypePass(b, tc.tag, tc.method, inputs, client)
					b.StopTimer()
					if client == nil && !reflect.DeepEqual(last, url.Values{"search": {"north & west"}, "offset": {"0"}}) {
						b.Fatal("encoded parameters changed")
					}
					b.ReportMetric(float64(len(inputs)), "types/op")
				})
			}
		}
	}
}

type parameterWireGuard struct {
	t      *testing.T
	method string
	calls  int
}

func (guard *parameterWireGuard) RoundTrip(r *http.Request) (*http.Response, error) {
	guard.calls++
	if r.Method != guard.method || r.URL.Scheme != "https" || r.URL.Host != "example.invalid" || r.URL.Path != "/parameters" {
		guard.t.Fatal("unexpected parameter request")
	}
	wantQuery := url.Values{"api_key": {"example-key"}, "format": {"json"}}
	if r.Method == http.MethodGet {
		wantQuery.Set("search", "north & west")
		wantQuery.Set("offset", "0")
		if r.Body != http.NoBody || r.Header.Get("Content-Type") != "" {
			guard.t.Fatal("query fields produced a body")
		}
	} else {
		defer r.Body.Close()
		if err := r.ParseMultipartForm(1 << 16); err != nil {
			guard.t.Fatal(err)
		}
		defer r.MultipartForm.RemoveAll()
		wantForm := url.Values{"search": {"north & west"}, "offset": {"0"}}
		if !reflect.DeepEqual(url.Values(r.MultipartForm.Value), wantForm) || len(r.MultipartForm.File) != 0 {
			guard.t.Fatal("multipart fields changed")
		}
	}
	if !reflect.DeepEqual(r.URL.Query(), wantQuery) {
		guard.t.Fatal("query parameters changed")
	}
	return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}, nil
}

func TestParameterTypeDiversity(t *testing.T) {
	for _, tc := range parameterWireCases {
		t.Run(tc.tag, func(t *testing.T) {
			inputs := parameterTypeInputs(tc.tag, 256)
			seen := make(map[reflect.Type]bool, len(inputs))
			client := route4me.NewClientWithOptions("example-key", 0, "https://example.invalid")
			guard := &parameterWireGuard{t: t, method: tc.method}
			client.Client.Transport = guard
			for _, input := range inputs {
				seen[reflect.TypeOf(input)] = true
			}
			if len(seen) != 256 {
				t.Fatalf("prepared %d distinct types, want 256", len(seen))
			}
			for pass := 1; pass <= 2; pass++ {
				want := url.Values{"search": {"north & west"}, "offset": {"0"}}
				if got := parameterTypePass(t, tc.tag, tc.method, inputs, nil); !reflect.DeepEqual(got, want) {
					t.Fatalf("encoder pass %d returned %v, want %v", pass, got, want)
				}
				parameterTypePass(t, tc.tag, tc.method, inputs, client)
				if guard.calls != pass*len(inputs) {
					t.Fatalf("pass %d made %d cumulative requests, want %d", pass, guard.calls, pass*len(inputs))
				}
			}
		})
	}
}
