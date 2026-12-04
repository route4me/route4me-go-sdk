package orders_test

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/route4me/route4me-go-sdk/orders"
)

// Each example uses the strict in-memory transport from platform_batches_test.go.
// These calls cannot reach a provider or modify real orders.
func ExampleV5Service_BatchCreatePlatformOrders() {
	f := newBatchFixture("https://example.invalid", batchCases()[0], 202, strings.NewReader(`{"status":true,"async":true}`))
	result, err := f.service.BatchCreatePlatformOrders([]orders.PlatformOrderFields{
		{"address_alias": json.RawMessage(`"synthetic"`)},
	}, nil)
	if err != nil {
		fmt.Println("batch creation failed")
		return
	}
	// Report the acknowledgment without assuming background completion.
	fmt.Println(string(result.Raw))
	// Output: {"status":true,"async":true}
}

func ExampleV5Service_BatchUpdatePlatformOrders() {
	f := newBatchFixture("https://example.invalid", batchCases()[1], 200, strings.NewReader(`[{"order_id":"synthetic-order"}]`))
	result, err := f.service.BatchUpdatePlatformOrders(&orders.PlatformBatchUpdateRequest{
		OrderIDs: []string{"9007199254740993", "opaque /?"},
		Data:     orders.PlatformOrderFields{"address_alias": json.RawMessage(`"synthetic"`)},
	})
	if err != nil {
		fmt.Println("batch update failed")
		return
	}
	fmt.Println(len(result))
	// Output: 1
}

func ExampleV5Service_BatchDeletePlatformOrders() {
	f := newBatchFixture("https://example.invalid", batchCases()[2], 200, strings.NewReader(`{"status":true}`))
	result, err := f.service.BatchDeletePlatformOrders([]string{"9007199254740993", "opaque /?"})
	if err != nil {
		fmt.Println("batch deletion failed")
		return
	}
	fmt.Println(string(result.Raw))
	// Output: {"status":true}
}

func ExampleV5Service_BatchUpdatePlatformOrdersByFilters() {
	tc := batchCases()[3]
	tc.payload = `{"data":{"address_alias":"synthetic"},"filters":{"order_ids":["synthetic-order"]}}`
	f := newBatchFixture("https://example.invalid", tc, 202, strings.NewReader(`{"status":true,"async":true}`))
	filters := orders.PlatformSearchFields{"order_ids": json.RawMessage(`["synthetic-order"]`)}
	result, err := f.service.BatchUpdatePlatformOrdersByFilters(&orders.PlatformBatchFilterRequest{
		Data:    orders.PlatformOrderFields{"address_alias": json.RawMessage(`"synthetic"`)},
		Filters: &filters,
	}, nil)
	if err != nil {
		fmt.Println("filtered batch update failed")
		return
	}
	fmt.Println(string(result.Raw))
	// Output: {"status":true,"async":true}
}
