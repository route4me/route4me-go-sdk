package route4me

import (
	"bytes"
	"flag"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

var loopbackReplies = []struct {
	path   string
	status int
	body   []byte
	err    error
}{
	{"/small", http.StatusOK, []byte("ready"), nil},
	{"/large", http.StatusOK, []byte(strings.Repeat("x", 64<<10)), nil},
	{"/error", http.StatusServiceUnavailable, []byte("unavailable"), InvalidStatusCode},
}

func loopbackHandler() http.Handler {
	mux := http.NewServeMux()
	for _, reply := range loopbackReplies {
		reply := reply
		mux.HandleFunc(reply.path, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(reply.status)
			w.Write(reply.body)
		})
	}
	return mux
}

var loopbackModes = []struct {
	name             string
	disableKeepAlive bool
}{
	{"KeepAlive", false},
	{"NewConnection", true},
}

func loopbackClient(t testing.TB, baseURL string, workers int, disableKeepAlive bool) *Client {
	transport := &http.Transport{
		DisableKeepAlives:   disableKeepAlive,
		MaxConnsPerHost:     workers,
		MaxIdleConnsPerHost: workers,
	}
	t.Cleanup(transport.CloseIdleConnections)
	client := NewClientWithOptions("example-key", 10*time.Second, baseURL)
	client.Client.Transport = transport
	return client
}

func loopbackCycle(client *Client, checkBytes bool) error {
	for _, reply := range loopbackReplies {
		body, status, err := client.DoNoDecodeWithStatus(http.MethodGet, reply.path, nil)
		if status != reply.status || err != reply.err || len(body) != len(reply.body) {
			return fmt.Errorf("%s: got status %d, %d bytes and error %v", reply.path, status, len(body), err)
		}
		if checkBytes && !bytes.Equal(body, reply.body) {
			return fmt.Errorf("%s: response bytes changed", reply.path)
		}
	}
	return nil
}

func runLoopbackCycles(t testing.TB, client *Client, workers, cycles int, checkBytes bool) {
	var wg sync.WaitGroup
	for worker := 0; worker < workers && worker < cycles; worker++ {
		wg.Add(1)
		go func(start int) {
			defer wg.Done()
			for i := start; i < cycles; i += workers {
				if err := loopbackCycle(client, checkBytes); err != nil {
					t.Error(err)
					return
				}
			}
		}(worker)
	}
	wg.Wait()
}

const loopbackDrainCycles = 8

var loopbackDrain = flag.String("loopback-drain", "", "loopback drain case, e.g. KeepAlive/Workers4")

// Each worker completes its assigned cycles before the optional sample. Close
// idle client connections and the server before returning the reused client.
func runLoopbackDrain(t *testing.T, workers int, disableKeepAlive bool, workersDone func()) *Client {
	t.Helper()
	var opened, closed int32
	server := httptest.NewUnstartedServer(loopbackHandler())
	server.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		switch state {
		case http.StateNew:
			atomic.AddInt32(&opened, 1)
		case http.StateClosed:
			atomic.AddInt32(&closed, 1)
		}
	}
	server.Start()
	client := loopbackClient(t, server.URL, workers, disableKeepAlive)
	defer func() {
		client.Client.CloseIdleConnections()
		server.Close()
		connections := int(atomic.LoadInt32(&opened))
		if done := int(atomic.LoadInt32(&closed)); done != connections {
			t.Errorf("closed %d of %d accepted connections", done, connections)
		}
		requests := loopbackDrainCycles * len(loopbackReplies)
		if disableKeepAlive {
			if connections != requests {
				t.Errorf("opened %d connections for %d requests", connections, requests)
			}
		} else if connections < 1 || connections >= requests || (workers == 1 && connections != 1) {
			t.Errorf("opened %d connections with %d workers", connections, workers)
		}
	}()
	runLoopbackCycles(t, client, workers, loopbackDrainCycles, true)
	if workersDone != nil {
		workersDone()
	}
	return client
}

func TestLoopbackTransportWorkloads(t *testing.T) {
	for _, mode := range loopbackModes {
		for _, workers := range []int{1, 4} {
			t.Run(fmt.Sprintf("%s/Workers%d", mode.name, workers), func(t *testing.T) {
				runLoopbackDrain(t, workers, mode.disableKeepAlive, nil)
			})
		}
	}
}

// On an authorized loopback worker, build the root package test binary once
// from the GOPATH checkout. Run each sample in a fresh process, for example:
//
//	go test -c -o transport-drain.test .
//	./transport-drain.test -test.run '^TestLoopbackTransportDrainObservation$' -test.v -loopback-drain KeepAlive/Workers4
//
// Alternate KeepAlive and NewConnection at Workers1 and Workers4 on the same
// runner. Each case runs eight three-request cycles. Record the commit, Go build
// and runtime settings, OS, architecture and CPU. Each sample observes absolute
// whole-process HeapAlloc after one GC and the current goroutine count. The first
// sample includes the live server and transport. The second follows client idle
// connection cleanup and server shutdown, with the client still live. Runtime
// and background goroutines also contribute. Collect timings in separate runs.
func TestLoopbackTransportDrainObservation(t *testing.T) {
	if *loopbackDrain == "" {
		t.Skip("select one loopback drain case in a fresh process with -loopback-drain")
	}
	for _, mode := range loopbackModes {
		for _, workers := range []int{1, 4} {
			if *loopbackDrain != fmt.Sprintf("%s/Workers%d", mode.name, workers) {
				continue
			}
			var workersDoneHeap uint64
			var workersDoneGoroutines int
			client := runLoopbackDrain(t, workers, mode.disableKeepAlive, func() {
				workersDoneHeap = postGCHeapAlloc()
				workersDoneGoroutines = runtime.NumGoroutine()
			})
			closedHeap := postGCHeapAlloc()
			closedGoroutines := runtime.NumGoroutine()
			runtime.KeepAlive(client)
			if t.Failed() {
				return
			}
			t.Logf("case=%s requests=%d", *loopbackDrain, loopbackDrainCycles*len(loopbackReplies))
			t.Logf("after_workers whole_process_post_gc_heap_alloc_bytes=%d goroutines=%d", workersDoneHeap, workersDoneGoroutines)
			t.Logf("after_shutdown whole_process_post_gc_heap_alloc_bytes=%d goroutines=%d", closedHeap, closedGoroutines)
			return
		}
	}
	t.Fatalf("unknown loopback drain case %q", *loopbackDrain)
}

// BenchmarkLoopbackTransport includes HTTP/1.1, the loopback TCP stack and the
// in-process server. One operation is a small GET, a 64 KiB GET and an HTTP
// error, in order on one worker. Workers share a client and its transport.
// A serial cycle warms the server and client before timing. During timing,
// workers check lengths, status and errors; the warm-up also checks every byte.
func BenchmarkLoopbackTransport(b *testing.B) {
	for _, mode := range loopbackModes {
		for _, workers := range []int{1, 4} {
			b.Run(fmt.Sprintf("%s/Workers%d", mode.name, workers), func(b *testing.B) {
				server := httptest.NewServer(loopbackHandler())
				b.Cleanup(server.Close)
				client := loopbackClient(b, server.URL, workers, mode.disableKeepAlive)
				if err := loopbackCycle(client, true); err != nil {
					b.Fatal(err)
				}
				var size int64
				for _, reply := range loopbackReplies {
					size += int64(len(reply.body))
				}
				b.SetBytes(size)
				b.ReportAllocs()
				b.ResetTimer()
				runLoopbackCycles(b, client, workers, b.N, false)
				b.StopTimer()
				b.ReportMetric(float64(len(loopbackReplies)), "requests/op")
			})
		}
	}
}
