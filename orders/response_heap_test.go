package orders_test

import (
	"flag"
	"net/http"
	"runtime"
	"testing"

	"github.com/route4me/route4me-go-sdk/orders"
)

var orderHeapCase = flag.String("order-heap-case", "", "response lifetime observation: raw-small, raw-large, decoded-small, or decoded-large")

var orderHeapCases = []struct {
	name  string
	raw   bool
	count int
}{
	{"raw-small", true, 1},
	{"raw-large", true, 1024},
	{"decoded-small", false, 1},
	{"decoded-large", false, 1024},
}

func orderHeapInputs(t *testing.T, count int) []mixedOrderResponse {
	t.Helper()
	return []mixedOrderResponse{
		{"large", makeOrderResponsePage(t, count), http.StatusOK, 257, nil},
		{"recovery", makeOrderResponsePage(t, 1), http.StatusOK, 7, nil},
	}
}

// Return only the first caller result. Drop the transport's references to the
// source pages and its last body before observing the caller's result.
func readOrderHeapPair(t *testing.T, service *orders.Service, transport *mixedOrderTransport, raw bool) mixedOrderResult {
	t.Helper()
	first, second := transport.responses[0], transport.responses[1]
	query := &orders.Query{}
	held := callMixedOrders(service, query, raw)
	last := callMixedOrders(service, query, raw)
	checkMixedOrders(t, second, last, raw)
	if transport.calls != 2 || transport.body.closes != 1 || transport.body.offset != len(second.page.payload) {
		t.Fatal("expected two consumed and closed order responses")
	}
	transport.responses = nil
	transport.body = nil
	checkMixedOrders(t, first, held, raw)
	return held
}

func TestOrderResponseHeapSequence(t *testing.T) {
	for _, tc := range orderHeapCases {
		t.Run(tc.name, func(t *testing.T) {
			inputs := orderHeapInputs(t, tc.count)
			service, transport := mixedOrderService(inputs)
			readOrderHeapPair(t, service, transport, tc.raw)
			if transport.responses != nil || transport.body != nil {
				t.Fatal("transport retained its input after the second read")
			}
		})
	}
}

func orderHeapAfterGC() uint64 {
	// Temporary encoder buffers in sync.Pool can survive one collection.
	runtime.GC()
	runtime.GC()
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	return stats.HeapAlloc
}

func TestOrderResponseHeapObservation(t *testing.T) {
	if *orderHeapCase == "" {
		t.Skip("select a single case in a fresh process with -order-heap-case")
	}
	for _, tc := range orderHeapCases {
		if tc.name != *orderHeapCase {
			continue
		}
		inputs := orderHeapInputs(t, tc.count)
		service, transport := mixedOrderService(inputs)
		before := orderHeapAfterGC()
		held := readOrderHeapPair(t, service, transport, tc.raw)
		withResult := orderHeapAfterGC()
		runtime.KeepAlive(held)
		held = mixedOrderResult{}
		afterRelease := orderHeapAfterGC()
		runtime.KeepAlive(inputs)
		runtime.KeepAlive(service)
		t.Logf("case=%s first_payload_bytes=%d second_payload_bytes=%d post_gc_heap_before_bytes=%d post_gc_heap_with_first_result_bytes=%d post_gc_heap_after_release_bytes=%d",
			tc.name, len(inputs[0].page.payload), len(inputs[1].page.payload), before, withResult, afterRelease)
		return
	}
	t.Fatalf("unknown -order-heap-case %q", *orderHeapCase)
}
