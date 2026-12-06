package addressbook_test

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/addressbook"
)

type removalBody struct {
	io.Reader
	closed *int32
}

func (body *removalBody) Close() error { atomic.AddInt32(body.closed, 1); return nil }

func TestV5AddressBookBatchRemoval(t *testing.T) {
	type reply struct {
		status int
		body   string
	}
	replies := map[string]reply{
		`{"address_ids":[9007199254740993,-7]}`: {200, `{"status":true}`},
		`{"address_ids":[-7,0]}`:                {202, "queued"},
		`{"address_ids":[3,4]}`:                 {403, "denied"},
		`{"address_ids":[5]}`:                   {307, "redirect"},
	}
	ids := []int64{9007199254740993, -7, -7, 0, 3, 4, 5}
	before := append([]int64(nil), ids...)
	s := addressbook.NewV5ServiceWithOptions("test +&", 5*time.Second, "https://example.invalid/modules")
	configured := s.Client.Client
	var mu sync.Mutex
	var bodyClosures int32
	gate := make(chan struct{})
	seen := make(map[string]int)
	active, peak := 0, 0
	configured.Transport = v5DeletionTransport(func(r *http.Request) (*http.Response, error) {
		if r.Body == nil {
			return nil, errors.New("missing request body")
		}
		defer r.Body.Close()
		data, err := io.ReadAll(r.Body)
		key := strings.TrimSpace(string(data))
		response, ok := replies[key]
		if !ok || err != nil || r.Method != http.MethodDelete || r.URL.Host != "example.invalid" ||
			r.URL.Path != "/modules/api/v5.0/address-book/addresses/delete" || r.URL.RawQuery != "api_key=test+%2B%26&format=json" ||
			r.Header.Get("Content-Type") != "application/json" {
			return nil, errors.New("unexpected delete request")
		}
		mu.Lock()
		seen[key]++
		active++
		if active > peak {
			peak = active
			if peak == 2 {
				close(gate)
			}
		}
		mu.Unlock()
		defer func() { mu.Lock(); active--; mu.Unlock() }()
		select {
		case <-gate:
		case <-time.After(3 * time.Second):
			return nil, errors.New("second worker never entered transport")
		}
		h := http.Header{"Location": {"https://redirect.invalid/job"}}
		h.Set("X-Job-Id", "example-job")
		return &http.Response{StatusCode: response.status, Header: h,
			Body: &removalBody{Reader: strings.NewReader(response.body), closed: &bodyClosures}}, nil
	})
	outcomes, err := s.DeleteByIDsInBatches(ids, 2, 2)
	if len(outcomes) != 4 || err == nil || err != outcomes[2].Err || peak != 2 || active != 0 ||
		atomic.LoadInt32(&bodyClosures) != 4 || !reflect.DeepEqual(ids, before) || s.Client.Client != configured || configured.CheckRedirect != nil {
		t.Fatalf("unexpected batches or client state: %v", err)
	}
	for key := range replies {
		if seen[key] != 1 {
			t.Fatalf("batch submitted %d times", seen[key])
		}
	}
	for i, size := range []int{2, 2, 2, 1} {
		if outcomes[i].Offset != 2*i || outcomes[i].Count != size {
			t.Fatal("batch results lost their input positions")
		}
	}
	immediate, queued := outcomes[0], outcomes[1]
	if immediate.Err != nil || immediate.Result == nil || immediate.Result.Status == nil || !*immediate.Result.Status ||
		queued.Err != nil || queued.Result == nil || queued.Result.Status != nil || queued.Result.JobID != "example-job" || queued.Result.StatusCode != 202 {
		t.Fatal("immediate or queued result changed")
	}
	for i, status := range []int{403, 307} {
		result := outcomes[i+2]
		var failure *addressbook.HTTPError
		if result.Result != nil || !errors.As(result.Err, &failure) || failure.StatusCode != status || !errors.Is(result.Err, route4me.InvalidStatusCode) {
			t.Fatal("batch HTTP error lost")
		}
	}
}

func TestV5AddressBookBatchRemovalLimits(t *testing.T) {
	large := int(^uint(0) >> 1)
	s, calls := v5DeletionExample("delete", `{"address_ids":[8,8]}`, 200, nil, `{"status":false}`)
	for _, ids := range [][]int64{nil, {}} {
		if got, err := s.DeleteByIDsInBatches(ids, 1, 1); err != nil || got == nil || len(got) != 0 {
			t.Fatal("empty batch result changed")
		}
	}
	for _, limits := range [][2]int{{0, 1}, {1, 0}, {-1, 2}} {
		if got, err := s.DeleteByIDsInBatches([]int64{7}, limits[0], limits[1]); got != nil || err == nil {
			t.Fatal("invalid limits accepted")
		}
	}
	if *calls != 0 {
		t.Fatal("empty or invalid batches reached transport")
	}
	got, err := s.DeleteByIDsInBatches([]int64{8, 8}, large, large)
	if err != nil || len(got) != 1 || got[0].Count != 2 || got[0].Result == nil || got[0].Result.Status == nil || *got[0].Result.Status || *calls != 1 {
		t.Fatal("large limits or explicit false status changed")
	}
	failure := errors.New("test transport failure")
	s.Client.Client.Transport = v5DeletionTransport(func(r *http.Request) (*http.Response, error) {
		r.Body.Close()
		return nil, failure
	})
	got, err = s.DeleteByIDsInBatches([]int64{1, 2}, 1, 1)
	if len(got) != 2 || !errors.Is(err, failure) || !errors.Is(got[1].Err, failure) || strings.Contains(err.Error(), "api_key") {
		t.Fatal("serial transport error lost or exposed request URL")
	}
}

func ExampleV5Service_DeleteByIDsInBatches() {
	s, _ := v5DeletionExample("delete", `{"address_ids":[11,12]}`, 202, http.Header{"Location": {"/jobs/example"}}, "")
	batches, err := s.DeleteByIDsInBatches([]int64{11, 12}, 100, 2)
	if err != nil {
		panic(err)
	}
	for _, batch := range batches {
		fmt.Println(batch.Offset, batch.Count, batch.Result.StatusCode, batch.Result.Location)
	}
	// Output: 0 2 202 /jobs/example
}
