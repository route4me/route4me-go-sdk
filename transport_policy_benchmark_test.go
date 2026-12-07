package route4me

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

// The SDK's raw request methods have no context argument. The cancellation
// case exercises a caller-owned transport that cancels a response body read.
type transportPolicyWorkload struct {
	name         string
	path         string
	timeout      time.Duration
	stopRedirect bool
	wantBody     string
	wantStatus   int
	wantErr      error
	wantCalls    int
	wantCloses   int
}

var transportPolicyWorkloads = []transportPolicyWorkload{
	{name: "Direct", path: "/direct", wantBody: "complete", wantStatus: http.StatusOK, wantCalls: 1, wantCloses: 1},
	{name: "DirectWithDeadline", path: "/direct", timeout: time.Minute, wantBody: "complete", wantStatus: http.StatusOK, wantCalls: 1, wantCloses: 1},
	{name: "FollowRedirect", path: "/redirect", wantBody: "complete", wantStatus: http.StatusOK, wantCalls: 2, wantCloses: 2},
	{name: "KeepRedirect", path: "/redirect", stopRedirect: true, wantBody: "redirect", wantStatus: http.StatusTemporaryRedirect, wantErr: InvalidStatusCode, wantCalls: 1, wantCloses: 1},
	{name: "CancelledRead", path: "/cancel", wantBody: "partial", wantStatus: http.StatusOK, wantErr: context.Canceled, wantCalls: 1, wantCloses: 1},
	{name: "DeadlineBeforeResponse", path: "/timeout", timeout: time.Millisecond, wantErr: context.DeadlineExceeded, wantCalls: 1},
}

type transportPolicyFixture struct {
	calls  int
	closes int32
}

// Return the buffered prefix before cancellation becomes visible on the next read.
type transportCancelReader struct {
	prefix *strings.Reader
	ctx    context.Context
	cancel context.CancelFunc
}

func (r transportCancelReader) Read(p []byte) (int, error) {
	if r.prefix.Len() > 0 {
		return r.prefix.Read(p)
	}
	r.cancel()
	return 0, r.ctx.Err()
}

func (f *transportPolicyFixture) RoundTrip(r *http.Request) (*http.Response, error) {
	f.calls++
	if r.Body != nil {
		r.Body.Close()
	}
	if r.URL.Host != "example.invalid" || r.Method != http.MethodGet {
		return nil, errors.New("unexpected workload request")
	}

	status := http.StatusOK
	var header http.Header
	var body io.Reader
	switch r.URL.Path {
	case "/direct", "/final":
		body = strings.NewReader("complete")
	case "/redirect":
		status = http.StatusTemporaryRedirect
		header = http.Header{"Location": {"/final"}}
		body = strings.NewReader("redirect")
	case "/cancel":
		// Model bytes already buffered when the transport owner cancels.
		ctx, cancel := context.WithCancel(r.Context())
		body = transportCancelReader{strings.NewReader("partial"), ctx, cancel}
	case "/timeout":
		if _, ok := r.Context().Deadline(); !ok {
			return nil, errors.New("request has no client deadline")
		}
		<-r.Context().Done()
		return nil, r.Context().Err()
	default:
		return nil, errors.New("unexpected workload path")
	}
	return &http.Response{StatusCode: status, Header: header, Body: reuseTestBody{body, &f.closes}, Request: r}, nil
}

func (w transportPolicyWorkload) client() (*Client, *transportPolicyFixture) {
	f := &transportPolicyFixture{}
	client := NewClientWithOptions("example-key", w.timeout, "https://example.invalid")
	client.Client.Transport = f
	if w.stopRedirect {
		client.Client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	}
	return client, f
}

func (w transportPolicyWorkload) check(t testing.TB, body []byte, status int, err error) {
	t.Helper()
	if (w.wantStatus == 0 && body != nil) || string(body) != w.wantBody || status != w.wantStatus || !errors.Is(err, w.wantErr) {
		t.Fatalf("got body %q, status %d, error %v; want %q, %d, %v", body, status, err, w.wantBody, w.wantStatus, w.wantErr)
	}
}

func TestTransportPolicyWorkloads(t *testing.T) {
	for _, w := range transportPolicyWorkloads {
		t.Run(w.name, func(t *testing.T) {
			client, f := w.client()
			body, status, err := client.DoNoDecodeWithStatus(http.MethodGet, w.path, nil)
			w.check(t, body, status, err)
			if f.calls != w.wantCalls || int(f.closes) != w.wantCloses {
				t.Fatalf("got %d requests and %d response closes; want %d and %d", f.calls, f.closes, w.wantCalls, w.wantCloses)
			}
		})
	}
}

// Each operation uses the same client and an in-memory transport. The expired
// deadline case includes the configured wait and scheduler latency; the two
// successful direct cases isolate the cost of configuring a deadline.
func BenchmarkTransportPolicy(b *testing.B) {
	for _, w := range transportPolicyWorkloads {
		b.Run(w.name, func(b *testing.B) {
			client, _ := w.client()
			b.ReportAllocs()
			b.ResetTimer()
			var body []byte
			var status int
			var err error
			for i := 0; i < b.N; i++ {
				body, status, err = client.DoNoDecodeWithStatus(http.MethodGet, w.path, nil)
			}
			b.StopTimer()
			w.check(b, body, status, err)
		})
	}
}
