package route4me

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

type serializationPoint struct {
	ID        json.Number `json:"id"`
	Latitude  float64     `json:"lat"`
	Longitude float64     `json:"lng"`
	Label     string      `json:"label"`
}

type serializationJSON struct {
	Points  []serializationPoint `json:"points"`
	Null    []string             `json:"null"`
	Empty   []string             `json:"empty"`
	Omitted string               `json:"omitted,omitempty"`
	Zero    *int                 `json:"zero"`
}

type serializationFixture struct {
	name   string
	input  interface{}
	fields map[string]string
}

func serializationJSONFixture(name string, points, labelBytes int) serializationFixture {
	zero := 0
	input := &serializationJSON{Points: make([]serializationPoint, points), Empty: []string{}, Zero: &zero}
	for i := range input.Points {
		input.Points[i] = serializationPoint{
			ID:       json.Number(strconv.FormatInt(9007199254740993+int64(i), 10)),
			Latitude: 38.123456789, Longitude: -121.987654321,
			Label: strings.Repeat("x", labelBytes) + "<>&\"\n",
		}
	}
	return serializationFixture{name: name, input: input}
}

// Dynamic struct creation and string generation happen before benchmark timers
// start. Every field has an explicit form tag and a deterministic nonempty value.
func serializationFormFixture(name string, count, valueBytes int) serializationFixture {
	fields := make([]reflect.StructField, count)
	values := make(map[string]string, count)
	for i := range fields {
		key := fmt.Sprintf("field_%03d", i)
		fields[i] = reflect.StructField{
			Name: fmt.Sprintf("Field%03d", i), Type: reflect.TypeOf(""),
			Tag: reflect.StructTag(fmt.Sprintf("form:%q", key)),
		}
		values[key] = strings.Repeat("v", valueBytes) + " & \" " + strconv.Itoa(i)
	}
	input := reflect.New(reflect.StructOf(fields))
	for i := range fields {
		input.Elem().Field(i).SetString(values[fmt.Sprintf("field_%03d", i)])
	}
	return serializationFixture{name: name, input: input.Interface(), fields: values}
}

func serializationFixtures() []serializationFixture {
	return []serializationFixture{
		serializationJSONFixture("JSONSmall2Points", 2, 8),
		serializationJSONFixture("JSONLarge4096Points", 4096, 64),
		serializationFormFixture("MultipartSmall2Fields", 2, 16),
		serializationFormFixture("MultipartLarge128Fields", 128, 256),
		serializationJSONFixture("JSONOutlier1MiBLabel", 1, 1<<20),
	}
}

// This transport consumes and closes each body entirely in memory. Its small
// fixed overhead is included only in OfflineClient cases, not ConstructBody.
// It never delegates to a network transport or uses a provider endpoint.
type serializationBenchmarkTransport struct{}

func (serializationBenchmarkTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	if request.URL.Scheme != "https" || request.URL.Host != "example.invalid" || request.Method != http.MethodPost {
		return nil, fmt.Errorf("unexpected serialization benchmark request")
	}
	if request.Body != nil {
		defer request.Body.Close()
		if _, err := io.Copy(io.Discard, request.Body); err != nil {
			return nil, err
		}
	}
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("")), Request: request}, nil
}

// BenchmarkRequestSerialization compares the current fresh-buffer construction
// path with complete client writes to a synthetic in-memory transport. Each
// LargeThenSmallPair operation is TWO requests; bytes/op and allocation counts
// cover the pair. Bytes are encoded body bytes, including multipart framing.
// Multipart boundaries and field order vary, but their encoded lengths do not.
//
// Fixture construction, prevalidation and size calculation are outside timed
// sections and warm encoding/reflection caches: these are steady-state cases.
// Detailed assertions never run inside the timed loops. Ordinary hosted tests
// compile these benchmarks and run the semantic guards without a -bench flag.
//
// These cases do not measure buffer-growth counts, live/peak heap, GC, retained
// capacity or concurrency, and do not evaluate pooling or pre-sizing. Future
// authorized measurements must record the commit, Go version, GOOS/GOARCH, CPU
// and GOMAXPROCS and compare repeated samples on the same runner. Profile and
// retention instrumentation belong in separate runs, coordinated with #126/#129.
func BenchmarkRequestSerialization(b *testing.B) {
	b.StopTimer()
	fixtures := serializationFixtures()
	workloads := []struct {
		name     string
		sequence []serializationFixture
	}{}
	for _, fixture := range fixtures[:4] {
		workloads = append(workloads, struct {
			name     string
			sequence []serializationFixture
		}{fixture.name, []serializationFixture{fixture}})
	}
	workloads = append(workloads, struct {
		name     string
		sequence []serializationFixture
	}{"LargeThenSmallPair", []serializationFixture{fixtures[4], fixtures[0]}})
	for _, workload := range workloads {
		b.Run(workload.name+"/ConstructBody", func(b *testing.B) {
			b.StopTimer()
			client := NewClientWithOptions("example-key", DefaultTimeout, "https://example.invalid")
			var bytesPerOperation int64
			for _, fixture := range workload.sequence {
				var body bytes.Buffer
				contentType, err := client.constructBody(fixture.input, &body)
				if err != nil {
					b.Fatal(err)
				}
				checkSerializationPayload(b, fixture, contentType, body.Bytes())
				bytesPerOperation += int64(body.Len())
			}
			var lastBody []byte
			var lastContentType string
			b.ReportAllocs()
			b.SetBytes(bytesPerOperation)
			b.ResetTimer()
			b.StartTimer()
			for i := 0; i < b.N; i++ {
				for _, fixture := range workload.sequence {
					var body bytes.Buffer
					var err error
					lastContentType, err = client.constructBody(fixture.input, &body)
					if err != nil {
						b.Fatal(err)
					}
					lastBody = body.Bytes()
				}
			}
			b.StopTimer()
			checkSerializationPayload(b, workload.sequence[len(workload.sequence)-1], lastContentType, lastBody)
			b.ReportMetric(float64(bytesPerOperation), "encoded-bytes/op")
			b.ReportMetric(float64(len(workload.sequence)), "requests/op")
			runtime.KeepAlive(lastBody)
		})
		b.Run(workload.name+"/OfflineClient", func(b *testing.B) {
			b.StopTimer()
			client := NewClientWithOptions("example-key", DefaultTimeout, "https://example.invalid")
			var bytesPerOperation int64
			for _, fixture := range workload.sequence {
				bytesPerOperation += checkSerializationRequest(b, client, fixture)
			}
			client.Client.Transport = serializationBenchmarkTransport{}
			b.ReportAllocs()
			b.SetBytes(bytesPerOperation)
			b.ResetTimer()
			b.StartTimer()
			for i := 0; i < b.N; i++ {
				for _, fixture := range workload.sequence {
					if _, err := client.DoNoDecode(http.MethodPost, "/serialization", fixture.input); err != nil {
						b.Fatal(err)
					}
				}
			}
			b.StopTimer()
			b.ReportMetric(float64(bytesPerOperation), "encoded-bytes/op")
			b.ReportMetric(float64(len(workload.sequence)), "requests/op")
		})
	}
}

func checkSerializationPayload(t testing.TB, fixture serializationFixture, contentType string, body []byte) {
	t.Helper()
	if fixture.fields == nil {
		input := fixture.input.(*serializationJSON)
		if contentType != "application/json" || !bytes.HasSuffix(body, []byte("\n")) {
			t.Fatal("JSON content type or encoder newline changed")
		}
		if !bytes.Contains(body, []byte(`9007199254740993`)) || !bytes.Contains(body, []byte(`38.123456789`)) ||
			!bytes.Contains(body, []byte(`-121.987654321`)) || !bytes.Contains(body, []byte(`\u003c\u003e\u0026\"\n`)) {
			t.Fatal("JSON precision or escaping changed")
		}
		var object map[string]json.RawMessage
		if err := json.Unmarshal(body, &object); err != nil {
			t.Fatal(err)
		}
		if len(object) != 4 || string(object["null"]) != "null" || string(object["empty"]) != "[]" || string(object["zero"]) != "0" {
			t.Fatal("JSON null, empty, omitted or explicit-zero distinction changed")
		}
		var points []serializationPoint
		if err := json.Unmarshal(object["points"], &points); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(points, input.Points) {
			t.Fatal("JSON point values changed")
		}
		return
	}
	mediaType, parameters, err := mime.ParseMediaType(contentType)
	if err != nil || mediaType != "multipart/form-data" || parameters["boundary"] == "" {
		t.Fatalf("multipart content type = %q, error = %v", contentType, err)
	}
	reader := multipart.NewReader(bytes.NewReader(body), parameters["boundary"])
	values := map[string]string{}
	for {
		part, err := reader.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		value, err := io.ReadAll(part)
		part.Close()
		if err != nil || part.FileName() != "" {
			t.Fatalf("unexpected multipart part: %v", err)
		}
		if _, duplicate := values[part.FormName()]; duplicate {
			t.Fatal("duplicate multipart field")
		}
		values[part.FormName()] = string(value)
	}
	if !reflect.DeepEqual(values, fixture.fields) {
		t.Fatal("multipart fields changed")
	}
}

type serializationInspectTransport func(*http.Request) (*http.Response, error)

func (f serializationInspectTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func checkSerializationRequest(t testing.TB, client *Client, fixture serializationFixture) int64 {
	t.Helper()
	var size int64
	client.Client.Transport = serializationInspectTransport(func(request *http.Request) (*http.Response, error) {
		if request.Method != http.MethodPost || request.URL.Scheme != "https" || request.URL.Host != "example.invalid" ||
			request.URL.Path != "/serialization" || !reflect.DeepEqual(request.URL.Query(), url.Values{"api_key": {"example-key"}, "format": {"json"}}) {
			t.Fatal("unexpected serialization request")
		}
		defer request.Body.Close()
		body, err := io.ReadAll(request.Body)
		if err != nil {
			t.Fatal(err)
		}
		checkSerializationPayload(t, fixture, request.Header.Get("Content-Type"), body)
		size = int64(len(body))
		if request.ContentLength != size || request.GetBody == nil {
			t.Fatal("request length or replay support changed")
		}
		replay, err := request.GetBody()
		if err != nil {
			t.Fatal(err)
		}
		copied, err := io.ReadAll(replay)
		replay.Close()
		if err != nil || !bytes.Equal(copied, body) {
			t.Fatal("request replay bytes changed")
		}
		return &http.Response{StatusCode: 200, Body: http.NoBody, Request: request}, nil
	})
	if _, err := client.DoNoDecode(http.MethodPost, "/serialization", fixture.input); err != nil {
		t.Fatal(err)
	}
	return size
}

func TestRequestSerializationFixtures(t *testing.T) {
	for _, fixture := range serializationFixtures() {
		t.Run(fixture.name, func(t *testing.T) {
			client := NewClientWithOptions("example-key", DefaultTimeout, "https://example.invalid")
			before, err := json.Marshal(fixture.input)
			if err != nil {
				t.Fatal(err)
			}
			checkSerializationRequest(t, client, fixture)
			after, err := json.Marshal(fixture.input)
			if err != nil || !bytes.Equal(before, after) {
				t.Fatal("serialization mutated fixture input")
			}
		})
	}
}

// Retain each replay closure until later large and small writes have completed.
// Future reuse experiments must preserve these bytes and each request's boundary.
func TestRequestSerializationRetainedReplay(t *testing.T) {
	fixtures := serializationFixtures()
	sequence := []serializationFixture{fixtures[0], fixtures[4], fixtures[0], fixtures[3], fixtures[2]}
	client := NewClientWithOptions("example-key", DefaultTimeout, "https://example.invalid")
	var requests []*http.Request
	var bodies [][]byte
	client.Client.Transport = serializationInspectTransport(func(request *http.Request) (*http.Response, error) {
		defer request.Body.Close()
		body, err := io.ReadAll(request.Body)
		if err != nil {
			return nil, err
		}
		requests = append(requests, request)
		bodies = append(bodies, body)
		return &http.Response{StatusCode: 200, Body: http.NoBody, Request: request}, nil
	})
	for _, fixture := range sequence {
		if _, err := client.DoNoDecode(http.MethodPost, "/serialization", fixture.input); err != nil {
			t.Fatal(err)
		}
	}
	for i, request := range requests {
		if request.GetBody == nil {
			t.Fatal("retained request has no replay body")
		}
		replay, err := request.GetBody()
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(replay)
		replay.Close()
		if err != nil || !bytes.Equal(body, bodies[i]) || int64(len(body)) != request.ContentLength {
			t.Fatal("later write changed retained request bytes")
		}
		checkSerializationPayload(t, sequence[i], request.Header.Get("Content-Type"), body)
	}
}

func TestRequestSerializationRedirectReplay(t *testing.T) {
	fixtures := serializationFixtures()
	for _, fixture := range []serializationFixture{fixtures[0], fixtures[3]} {
		for _, status := range []int{http.StatusTemporaryRedirect, http.StatusPermanentRedirect} {
			t.Run(fmt.Sprintf("%s/%d", fixture.name, status), func(t *testing.T) {
				client := NewClientWithOptions("example-key", DefaultTimeout, "https://example.invalid")
				var original []byte
				var contentType string
				calls := 0
				client.Client.Transport = serializationInspectTransport(func(request *http.Request) (*http.Response, error) {
					calls++
					if calls > 2 || request.Method != http.MethodPost || request.URL.Host != "example.invalid" {
						return nil, fmt.Errorf("unexpected serialization redirect request")
					}
					defer request.Body.Close()
					body, err := io.ReadAll(request.Body)
					if err != nil {
						return nil, err
					}
					if calls == 1 {
						original, contentType = body, request.Header.Get("Content-Type")
						return &http.Response{StatusCode: status, Header: http.Header{"Location": {"/replay"}}, Body: http.NoBody, Request: request}, nil
					}
					if request.URL.Path != "/replay" || !bytes.Equal(body, original) || request.ContentLength != int64(len(original)) || request.Header.Get("Content-Type") != contentType {
						t.Fatal("redirect changed request bytes, length or content type")
					}
					checkSerializationPayload(t, fixture, contentType, body)
					return &http.Response{StatusCode: 200, Body: http.NoBody, Request: request}, nil
				})
				if _, err := client.DoNoDecode(http.MethodPost, "/serialization", fixture.input); err != nil {
					t.Fatal(err)
				}
				if calls != 2 {
					t.Fatalf("redirect made %d requests, want 2", calls)
				}
			})
		}
	}
}
