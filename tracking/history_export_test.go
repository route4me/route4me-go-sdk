package tracking_test

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/tracking"
)

type historyExportFixture struct {
	host, path, contentType string
	memberID                int64
	status, calls, closed   int
	payload                 []byte
	transportErr, readErr   error
	deadlineSeen            bool
}

type historyExportBody struct {
	reader  *bytes.Reader
	fixture *historyExportFixture
}

func (body *historyExportBody) Read(p []byte) (int, error) {
	n, err := body.reader.Read(p)
	if err == io.EOF && body.fixture.readErr != nil {
		return n, body.fixture.readErr
	}
	return n, err
}

func (body *historyExportBody) Close() error {
	body.fixture.closed++
	return nil
}

func (fixture *historyExportFixture) RoundTrip(request *http.Request) (*http.Response, error) {
	fixture.calls++
	if request.Body != nil {
		defer request.Body.Close()
		body, err := io.ReadAll(request.Body)
		if err != nil || len(body) != 0 {
			return nil, fmt.Errorf("unexpected export request body: %v", err)
		}
	}
	if request.Method != http.MethodGet || request.URL.Scheme != "https" || request.URL.Host != fixture.host || request.URL.Path != fixture.path {
		return nil, fmt.Errorf("unexpected member-history export request")
	}
	want := url.Values{
		"api_key": []string{"example-key"}, "format": []string{"json"},
		"member_id": []string{strconv.FormatInt(fixture.memberID, 10)},
	}
	if !reflect.DeepEqual(request.URL.Query(), want) || request.Header.Get("Content-Type") != "" || request.Header.Get("Authorization") != "" {
		return nil, fmt.Errorf("unexpected member-history query or headers")
	}
	_, fixture.deadlineSeen = request.Context().Deadline()
	if fixture.transportErr != nil {
		return nil, fixture.transportErr
	}
	return &http.Response{
		StatusCode: fixture.status,
		Header:     http.Header{"Content-Type": []string{fixture.contentType}},
		Body:       &historyExportBody{reader: bytes.NewReader(fixture.payload), fixture: fixture},
		Request:    request,
	}, nil
}

func newHistoryExportFixture(payload []byte) (*tracking.V5Service, *historyExportFixture) {
	fixture := &historyExportFixture{
		host: "example.invalid", path: "/modules/api/v5.0/tracking-history/export",
		memberID: 101, status: http.StatusOK, contentType: "application/json", payload: payload,
	}
	service := tracking.NewV5ServiceWithOptions("example-key", 37*time.Second, "https://example.invalid/modules")
	service.Client.Client.Transport = fixture
	return service, fixture
}

// ExportMemberHistory returns the published GET export as JSON bytes. The
// synthetic in-memory transport below makes no provider call. In an application,
// use tracking.NewV5Service(apiKey), or configure a client and timeout with
// NewV5ServiceWithOptions. No POST/file-format or asynchronous export is invoked.
func ExampleV5Service_ExportMemberHistory() {
	service, _ := newHistoryExportFixture([]byte(`{"data":[{"s":0,"su":"mph","lt":"40.6643","m":101,"lg":"-74.12118","d":0,"ts":1700000000,"ts_friendly":"2023-11-14 22:13:20","src":"R4M"}]}`))
	data, err := service.ExportMemberHistory(101)
	if err != nil {
		fmt.Println("Export history failed:", err)
		return
	}
	fmt.Println(string(data))

	// Output:
	// {"data":[{"s":0,"su":"mph","lt":"40.6643","m":101,"lg":"-74.12118","d":0,"ts":1700000000,"ts_friendly":"2023-11-14 22:13:20","src":"R4M"}]}
}

func TestHistoryExportRawBytesAndClient(t *testing.T) {
	for _, payload := range [][]byte{
		[]byte("{\n  \"data\": []\n}\n"),
		[]byte(`{"data":null}`),
		[]byte(`{"data":[{"m":9223372036854775807,"ts":1700000000,"lt":"0.0","lg":"0.0","s":0}]}`),
		[]byte("not JSON\x00\xff"),
		{},
	} {
		service, fixture := newHistoryExportFixture(payload)
		fixture.memberID = 9223372036854775807
		client := service.Client.Client
		data, err := service.ExportMemberHistory(fixture.memberID)
		if err != nil || !bytes.Equal(data, payload) || fixture.calls != 1 || fixture.closed != 1 {
			t.Fatalf("bytes = %q, calls = %d, closed = %d, error = %v", data, fixture.calls, fixture.closed, err)
		}
		if service.Client.Client != client || client.Transport != fixture || client.Timeout != 37*time.Second || !fixture.deadlineSeen {
			t.Fatal("configured HTTP client, transport or timeout was not preserved")
		}
	}
}

func TestHistoryExportDefaultHost(t *testing.T) {
	service := tracking.NewV5Service("example-key")
	fixture := &historyExportFixture{
		host: "wh.route4me.com", path: "/modules/api/v5.0/tracking-history/export",
		memberID: 1, status: http.StatusOK, payload: []byte(`{"data":[]}`),
	}
	service.Client.Client.Transport = fixture
	if _, err := service.ExportMemberHistory(1); err != nil {
		t.Fatal(err)
	}
	if service.Client.BaseURL != tracking.V5BaseURL || service.Client.Client.Timeout != route4me.DefaultTimeout || fixture.calls != 1 || fixture.closed != 1 {
		t.Fatal("default host or shared client options changed")
	}
}

func TestHistoryExportErrors(t *testing.T) {
	for _, status := range []int{http.StatusBadRequest, http.StatusNotFound, http.StatusAccepted} {
		service, fixture := newHistoryExportFixture([]byte("uninterpreted response"))
		fixture.status = status
		fixture.contentType = "text/plain"
		data, err := service.ExportMemberHistory(101)
		if err != route4me.InvalidStatusCode || string(data) != "uninterpreted response" || fixture.calls != 1 || fixture.closed != 1 {
			t.Errorf("status %d: bytes = %q, closed = %d, error = %v", status, data, fixture.closed, err)
		}
	}
	transportErr := errors.New("synthetic export transport failure")
	service, fixture := newHistoryExportFixture(nil)
	fixture.transportErr = transportErr
	if data, err := service.ExportMemberHistory(101); !errors.Is(err, transportErr) || len(data) != 0 || fixture.calls != 1 || fixture.closed != 0 {
		t.Fatalf("transport failure: bytes = %q, error = %v", data, err)
	}
	readErr := errors.New("synthetic export read failure")
	for _, status := range []int{http.StatusOK, http.StatusBadRequest} {
		service, fixture = newHistoryExportFixture([]byte("partial response"))
		fixture.status = status
		fixture.readErr = readErr
		data, err := service.ExportMemberHistory(101)
		if !errors.Is(err, readErr) || string(data) != "partial response" || fixture.closed != 1 {
			t.Errorf("status %d read failure: bytes = %q, closed = %d, error = %v", status, data, fixture.closed, err)
		}
	}
}

func TestHistoryExportInvalidMember(t *testing.T) {
	service, fixture := newHistoryExportFixture(nil)
	for _, memberID := range []int64{0, -1} {
		if data, err := service.ExportMemberHistory(memberID); err == nil || data != nil {
			t.Errorf("member %d: bytes = %q, error = %v", memberID, data, err)
		}
	}
	if fixture.calls != 0 {
		t.Fatalf("invalid member sent %d requests", fixture.calls)
	}
}
