package route4me

import (
	"flag"
	"io"
	"net/http"
	"runtime"
	"testing"
)

var requestHeapSequence = flag.String("request-heap-sequence", "", "request sizes for the heap observation: small-small or outlier-small")

// Both sequences make two JSON writes on the same client. Return before the
// heap observation so neither caller inputs nor responses are kept by the driver.
func writeRequestHeapSequence(t *testing.T, client *Client, outlierFirst bool) {
	t.Helper()
	for i := 0; i < 2; i++ {
		points, labelBytes := 2, 8
		if i == 0 && outlierFirst {
			points, labelBytes = 1, 1<<20
		}
		input := serializationJSONFixture("", points, labelBytes).input
		body, status, err := client.DoNoDecodeWithStatus(http.MethodPost, "/serialization", input)
		if err != nil || status != http.StatusOK || len(body) != 0 {
			t.Fatalf("request %d: status %d, response bytes %d, error %v", i+1, status, len(body), err)
		}
	}
}

func TestRequestSerializationHeapSequence(t *testing.T) {
	for _, tc := range []struct {
		name         string
		outlierFirst bool
	}{
		{"small-small", false},
		{"outlier-small", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			small := serializationJSONFixture("small", 2, 8)
			want := []serializationFixture{small, small}
			if tc.outlierFirst {
				want[0] = serializationJSONFixture("outlier", 1, 1<<20)
			}
			client := NewClientWithOptions("example-key", DefaultTimeout, "https://example.invalid")
			calls := 0
			client.Client.Transport = serializationInspectTransport(func(req *http.Request) (*http.Response, error) {
				defer req.Body.Close()
				if calls >= len(want) || req.Method != http.MethodPost || req.URL.Host != "example.invalid" || req.URL.Path != "/serialization" {
					t.Fatalf("unexpected request %d: %s %s", calls+1, req.Method, req.URL.Path)
				}
				body, err := io.ReadAll(req.Body)
				if err != nil || int64(len(body)) != req.ContentLength {
					t.Fatalf("request %d: read %d bytes, content length %d, error %v", calls+1, len(body), req.ContentLength, err)
				}
				checkSerializationPayload(t, want[calls], req.Header.Get("Content-Type"), body)
				calls++
				return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody, Request: req}, nil
			})
			writeRequestHeapSequence(t, client, tc.outlierFirst)
			if calls != len(want) {
				t.Fatalf("sent %d requests, want %d", calls, len(want))
			}
		})
	}
}

func postGCHeapAlloc() uint64 {
	runtime.GC()
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	return stats.HeapAlloc
}

// On the measurement worker, build the root package test binary once from its
// GOPATH checkout. Run each condition in its own fresh process:
//
//	go test -c -o request-heap.test .
//	./request-heap.test -test.run '^TestRequestSerializationHeapObservation$' -test.v -request-heap-sequence small-small
//	./request-heap.test -test.run '^TestRequestSerializationHeapObservation$' -test.v -request-heap-sequence outlier-small
//
// Alternate conditions across repeated fresh processes on the same runner.
// Record commit, Go version, build flags, GOOS/GOARCH, CPU, GOMAXPROCS, GOGC
// and GOMEMLIMIT. Both absolute samples follow one forced GC. They include the
// whole process, including runtime and encoder caches. The fixture holds only
// the reused client across the second collection. Compare sample distributions
// separately from timing runs; automatic GC may also occur during either write.
func TestRequestSerializationHeapObservation(t *testing.T) {
	if *requestHeapSequence == "" {
		t.Skip("select one sequence in a fresh process with -request-heap-sequence")
	}
	if *requestHeapSequence != "small-small" && *requestHeapSequence != "outlier-small" {
		t.Fatalf("unknown request heap sequence %q", *requestHeapSequence)
	}
	client := NewClientWithOptions("example-key", DefaultTimeout, "https://example.invalid")
	client.Client.Transport = serializationBenchmarkTransport{}
	before := postGCHeapAlloc()
	writeRequestHeapSequence(t, client, *requestHeapSequence == "outlier-small")
	after := postGCHeapAlloc()
	runtime.KeepAlive(client)
	t.Logf("sequence=%s requests=2 whole_process_post_gc_heap_alloc_before_bytes=%d whole_process_post_gc_heap_alloc_after_bytes=%d", *requestHeapSequence, before, after)
}
