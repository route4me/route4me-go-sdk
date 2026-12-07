package orders_test

import (
	"testing"

	"github.com/route4me/route4me-go-sdk/orders"
)

// BenchmarkOrderMixedResponses repeats one scripted sequence on one reused client.
// Each operation includes every response: large, fragmented small, malformed,
// partially populated, read failures, HTTP failure, trailing JSON, empty body,
// null/empty collections, and a successful small recovery. RawWithStatus does
// not decode JSON; GetAll retains the legacy Do error contract.
//
// Fixture/client setup and final validation are untimed. Timed work includes
// the strict in-memory transport, body fragmentation, request/response handling,
// and expected-error checks. Only the final result is retained, so this is not
// a retained-heap, GC or network measurement. Normal CI only compiles this source.
func BenchmarkOrderMixedResponses(b *testing.B) {
	responses := mixedOrderResponses(b)
	var size int64
	for _, item := range responses {
		size += int64(len(item.page.payload))
	}
	for _, raw := range []bool{true, false} {
		name := "GetAll"
		if raw {
			name = "RawWithStatus"
		}
		b.Run(name, func(b *testing.B) {
			service, transport := mixedOrderService(responses)
			query := &orders.Query{}
			var result mixedOrderResult
			b.ReportAllocs()
			b.SetBytes(size)
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				for _, item := range responses {
					result = callMixedOrders(service, query, raw)
					if (result.err != nil) != item.expectsError(raw) {
						b.Fatalf("%s: unexpected error: %v", item.name, result.err)
					}
				}
			}
			b.StopTimer()
			checkMixedOrders(b, responses[len(responses)-1], result, raw)
			if transport.calls != b.N*len(responses) || transport.body.closes != 1 {
				b.Fatal("workload changed its request count or final body closure")
			}
			b.ReportMetric(float64(len(responses)), "responses/op")
			b.ReportMetric(float64(size), "response-bytes/op")
		})
	}
}
