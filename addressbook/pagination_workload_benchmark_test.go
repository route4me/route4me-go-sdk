package addressbook_test

import (
	"fmt"
	"testing"

	"github.com/route4me/route4me-go-sdk/addressbook"
)

// BenchmarkContactPagination measures a caller-driven sequence on a reused
// service, including strict in-memory transport and decoding overhead. One
// iteration is the entire named sequence, not one page. Only the latest page is
// retained by the caller. This is buffered body consumption, not a streaming API.
// Fixture generation and validation are outside timing. It does not measure
// network throughput, peak memory, post-drain retention or concurrent workloads.
func BenchmarkContactPagination(b *testing.B) {
	for _, workload := range []struct {
		name   string
		counts []int
	}{
		{"OneSmallPage", []int{1}},
		{"EightSmallPages", []int{16, 16, 16, 16, 16, 16, 16, 16}},
		{"FourLargePages", []int{1024, 1024, 1024, 1024}},
		{"LargeSmallEmpty", []int{1024, 1, 0}},
	} {
		for _, fragment := range []int{0, 17, 4096} {
			b.Run(fmt.Sprintf("%s/fragment_%d", workload.name, fragment), func(b *testing.B) {
				pages := make([]paginationWorkloadPage, len(workload.counts))
				var size int64
				for i, count := range workload.counts {
					pages[i] = makePaginationWorkloadPage(b, i+1, count)
					size += int64(len(pages[i].payload))
				}
				service, fixture, queries := paginationWorkloadService(pages, fragment)
				// Warm the reused service and verify every payload before timing.
				for i := range queries {
					page, err := service.ListPage(&queries[i])
					if err != nil {
						b.Fatal(err)
					}
					checkPaginationWorkloadPage(b, pages[i], page)
				}
				if fixture.calls != len(pages) || fixture.closed != len(pages) || fixture.bytesRead != size {
					b.Fatal("warmup request/read/closure counts changed")
				}
				fixture.calls, fixture.closed, fixture.reads, fixture.bytesRead = 0, 0, 0, 0
				var last *addressbook.V5ContactPage
				var err error
				b.ReportAllocs()
				b.SetBytes(size)
				b.ResetTimer()
				for n := 0; n < b.N; n++ {
					for i := range queries {
						last, err = service.ListPage(&queries[i])
						if err != nil {
							b.Fatal(err)
						}
					}
				}
				b.StopTimer()
				if fixture.calls != b.N*len(pages) || fixture.closed != fixture.calls || fixture.bytesRead != int64(b.N)*size {
					b.Fatal("timed request/read/closure counts changed")
				}
				checkPaginationWorkloadPage(b, pages[len(pages)-1], last)
				b.ReportMetric(float64(len(pages)), "pages/op")
				b.ReportMetric(float64(fixture.reads)/float64(b.N), "reads/op")
			})
		}
	}
}
