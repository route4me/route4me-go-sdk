package depots_test

import (
	"encoding/json"
	"fmt"
	"net/url"

	"github.com/route4me/route4me-go-sdk/depots"
)

func ExampleService_Get() {
	// The example uses a strict in-memory transport and synthetic account data.
	fixture := newDepotFixture("", "/api/v1/depot/synthetic-depot", nil, 200, []byte(`{"data":{"detected_depot_id":"synthetic-depot"},"metadata":{}}`))
	response, err := fixture.service.Get("synthetic-depot")
	if err != nil {
		fmt.Println("depot lookup failed:", err)
		return
	}
	var result struct {
		Data struct {
			ID string `json:"detected_depot_id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(response.Body, &result); err != nil {
		fmt.Println("response decoding failed:", err)
		return
	}
	fmt.Println(response.StatusCode, result.Data.ID)
	// Output: 200 synthetic-depot
}

func ExampleService_List() {
	// Decode only the fields the application needs; the response retains all bytes.
	algorithm := "synthetic-algorithm"
	fixture := newDepotFixture("", "/api/v1/depot/", url.Values{"member_id": {"synthetic-member"}, "algo_id": {algorithm}}, 200, []byte(`{"data":[{"detected_depot_id":1},{"detected_depot_id":2}]}`))
	response, err := fixture.service.List("synthetic-member", &depots.ListOptions{AlgorithmID: &algorithm})
	if err != nil {
		fmt.Println("depot list failed:", err)
		return
	}
	var result struct {
		Data []json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(response.Body, &result); err != nil {
		fmt.Println("response decoding failed:", err)
		return
	}
	fmt.Println(response.StatusCode, len(result.Data))
	// Output: 200 2
}
