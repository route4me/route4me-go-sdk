package orders_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"testing"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/orders"
)

type orderResponsePage struct {
	payload []byte
	count   int
}

func makeOrderResponsePage(tb testing.TB, count int) orderResponsePage {
	tb.Helper()
	records := make([]orders.Order, count)
	custom := json.RawMessage(`{"delivery_window":"morning","priority":2}`)
	for i := range records {
		records[i] = orders.Order{
			ID: 9007199254740993 + uint64(i), Address1: "Example Street", AddressAlias: "Delivery",
			CachedLatitude: 40.75, CachedLongitude: -73.99, Pending: true, CustomData: &custom,
		}
	}
	payload, err := json.Marshal(struct {
		Results []orders.Order `json:"results"`
		Total   int            `json:"total"`
	}{records, count})
	if err != nil {
		tb.Fatal(err)
	}
	return orderResponsePage{payload: payload, count: count}
}

func orderResponseService() (*orders.Service, *orderResponsePage) {
	page := &orderResponsePage{}
	client := route4me.NewClientWithOptions("example-key", route4me.DefaultTimeout, "https://example.invalid")
	client.Client.Transport = exampleTransport(func(request *http.Request) (*http.Response, error) {
		if request.Body != nil {
			request.Body.Close()
		}
		return &http.Response{
			StatusCode: http.StatusOK, Request: request, ContentLength: int64(len(page.payload)),
			Body: io.NopCloser(bytes.NewReader(page.payload)),
		}, nil
	})
	return &orders.Service{Client: client}, page
}

func checkOrderResponse(tb testing.TB, page orderResponsePage, result []orders.Order, total int) {
	tb.Helper()
	if total != page.count || len(result) != page.count {
		tb.Fatalf("got %d records and total %d, want %d", len(result), total, page.count)
	}
	for i, item := range result {
		if item.ID != 9007199254740993+uint64(i) || item.Address1 != "Example Street" || !item.Pending || item.CustomData == nil || string(*item.CustomData) != `{"delivery_window":"morning","priority":2}` {
			tb.Fatalf("order %d changed on decode", i)
		}
	}
}

func TestOrderResponseWorkloads(t *testing.T) {
	service, current := orderResponseService()
	for _, count := range []int{1024, 1} {
		*current = makeOrderResponsePage(t, count)
		raw, err := service.Client.DoNoDecode(http.MethodGet, "/api.v4/order.php", &orders.Query{})
		if err != nil || !bytes.Equal(raw, current.payload) {
			t.Fatalf("raw orders page differs: %v", err)
		}
		result, total, err := service.GetAll(&orders.Query{})
		if err != nil {
			t.Fatal(err)
		}
		checkOrderResponse(t, *current, result, total)
	}
}

// BenchmarkOrderListResponse measures raw and decoded reads of the same pages.
// The paired workload processes a large page followed by a small one per iteration.
func BenchmarkOrderListResponse(b *testing.B) {
	small, large := makeOrderResponsePage(b, 1), makeOrderResponsePage(b, 1024)
	for _, workload := range []struct {
		name  string
		pages []orderResponsePage
	}{
		{"OneOrder", []orderResponsePage{small}},
		{"1024Orders", []orderResponsePage{large}},
		{"1024ThenOne", []orderResponsePage{large, small}},
	} {
		var size int64
		for _, page := range workload.pages {
			size += int64(len(page.payload))
		}
		for _, mode := range []string{"Raw", "GetAll"} {
			b.Run(workload.name+"/"+mode, func(b *testing.B) {
				service, current := orderResponseService()
				query := &orders.Query{}
				var raw []byte
				var result []orders.Order
				var total int
				var err error
				b.ReportAllocs()
				b.SetBytes(size)
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					for _, page := range workload.pages {
						*current = page
						if mode == "Raw" {
							raw, err = service.Client.DoNoDecode(http.MethodGet, "/api.v4/order.php", query)
						} else {
							result, total, err = service.GetAll(query)
						}
						if err != nil {
							b.Fatal(err)
						}
					}
				}
				b.StopTimer()
				b.ReportMetric(float64(len(workload.pages)), "pages/op")
				if mode == "GetAll" {
					checkOrderResponse(b, *current, result, total)
				} else if !bytes.Equal(raw, current.payload) {
					b.Fatal("raw order page changed")
				}
			})
		}
	}
}
