package route4me

import (
	"bytes"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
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

func TestLoopbackTransportWorkloads(t *testing.T) {
	for _, mode := range loopbackModes {
		for _, workers := range []int{1, 4} {
			t.Run(fmt.Sprintf("%s/Workers%d", mode.name, workers), func(t *testing.T) {
				var opened int32
				server := httptest.NewUnstartedServer(loopbackHandler())
				server.Config.ConnState = func(_ net.Conn, state http.ConnState) {
					if state == http.StateNew {
						atomic.AddInt32(&opened, 1)
					}
				}
				server.Start()
				t.Cleanup(server.Close)
				client := loopbackClient(t, server.URL, workers, mode.disableKeepAlive)
				cycles := 2 * workers
				runLoopbackCycles(t, client, workers, cycles, true)
				connections := int(atomic.LoadInt32(&opened))
				requests := cycles * len(loopbackReplies)
				if mode.disableKeepAlive {
					if connections != requests {
						t.Fatalf("opened %d connections for %d requests", connections, requests)
					}
				} else if connections < 1 || connections >= requests || (workers == 1 && connections != 1) {
					t.Fatalf("opened %d connections with %d workers", connections, workers)
				}
			})
		}
	}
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
