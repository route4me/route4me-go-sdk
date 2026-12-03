package route4me

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestReusedClientConnectionAfterHTTPError(t *testing.T) {
	// Check the TCP connection identity across success, failure and recovery.
	addresses := make(chan string, 3)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		addresses <- r.RemoteAddr
		if r.URL.Path == "/error" {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
		fmt.Fprint(w, r.URL.Path)
	}))
	defer server.Close()
	client := NewClientWithOptions("example-key", 5*time.Second, server.URL)
	transport := &http.Transport{}
	defer transport.CloseIdleConnections()
	client.Client.Transport = transport
	var first string
	for _, path := range []string{"/before", "/error", "/after"} {
		body, status, err := client.DoNoDecodeWithStatus(http.MethodGet, path, nil)
		wantStatus, wantErr := http.StatusOK, error(nil)
		if path == "/error" {
			wantStatus, wantErr = http.StatusServiceUnavailable, InvalidStatusCode
		}
		if string(body) != path || status != wantStatus || err != wantErr {
			t.Fatalf("%s: body %q, status %d, error %v", path, body, status, err)
		}
		addr := <-addresses
		if first == "" {
			first = addr
		} else if first != addr {
			t.Fatal("request did not reuse the original connection")
		}
	}
}

type reuseTestBody struct {
	io.Reader
	closed *int32
}

func (body reuseTestBody) Close() error {
	atomic.AddInt32(body.closed, 1)
	return nil
}

func TestReusedClientConcurrentResponses(t *testing.T) {
	const count = 16
	client := NewClientWithOptions("example-key", 0, "https://example.invalid")
	var closed int32
	client.Client.Transport = responseStatusTransport(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       reuseTestBody{strings.NewReader(r.URL.Query().Get("value")), &closed},
			Request:    r,
		}, nil
	})
	start := make(chan struct{})
	var wg sync.WaitGroup
	var results [count][]byte
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			want := "response-" + strconv.Itoa(i)
			query := &struct {
				Value string `http:"value"`
			}{Value: want}
			<-start
			body, err := client.DoNoDecode(http.MethodGet, "/parallel", query)
			if err != nil || string(body) != want {
				t.Errorf("request %d: body %q, error %v", i, body, err)
				return
			}
			results[i] = body
		}(i)
	}
	close(start)
	wg.Wait()
	if atomic.LoadInt32(&closed) != count {
		t.Fatalf("closed %d bodies, want %d", closed, count)
	}
	for i, body := range results {
		if string(body) != "response-"+strconv.Itoa(i) {
			t.Fatalf("response %d did not retain its contents", i)
		}
		body[0] = 'X'
	}
}
