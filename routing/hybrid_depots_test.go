package routing_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/route4me/route4me-go-sdk/routing"
)

func ExampleService_AddDepotsToHybridOptimization() {
	// For an account, set Service.Client to route4me.NewClientWithOptions(apiKey,
	// route4me.DefaultTimeout, "https://api.route4me.com").
	service, _ := newOptimizationFixture(http.MethodPost, "/api/change_hybrid_optimization_depot.php", nil,
		`{"optimization_problem_id":"demo","delete_old_depots":false,"new_depots":[{"address":"Depot A","lat":0,"lng":36.8},{"address":"Depot B","lat":51.5,"lng":0}]}`,
		`{"status":true}`)
	ok, err := service.AddDepotsToHybridOptimization(&routing.HybridDepotParameters{
		ProblemID: "demo",
		NewDepots: []routing.HybridDepot{
			{Address: "Depot A", Latitude: 0, Longitude: 36.8},
			{Address: "Depot B", Latitude: 51.5, Longitude: 0},
		},
	})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("Depots added:", ok)
	// Output: Depots added: true
}

func TestHybridDepotChanges(t *testing.T) {
	const body = `{"optimization_problem_id":"demo","delete_old_depots":true,"new_depots":[{"address":"Depot A","lat":38,"lng":-121}]}`
	params := &routing.HybridDepotParameters{
		ProblemID:       "demo",
		DeleteOldDepots: true,
		NewDepots:       []routing.HybridDepot{{Address: "Depot A", Latitude: 38, Longitude: -121}},
	}
	for _, tc := range []struct {
		name     string
		response string
		status   int
		want     bool
		wantErr  bool
	}{
		{"replaced", `{"status":true}`, http.StatusOK, true, false},
		{"declined", `{"status":false}`, http.StatusOK, false, false},
		{"malformed", `{"status":`, http.StatusOK, false, true},
		{"invalid status", `{"status":true,"status":"invalid"}`, http.StatusOK, false, true},
		{"HTTP error", `{"errors":["unknown optimization"]}`, http.StatusBadRequest, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service, fixture := newOptimizationFixture(http.MethodPost, "/api/change_hybrid_optimization_depot.php", nil, body, tc.response)
			fixture.status = tc.status
			got, err := service.AddDepotsToHybridOptimization(params)
			if got != tc.want || (err != nil) != tc.wantErr || fixture.calls != 1 {
				t.Fatalf("status = %v, error = %v, requests = %d", got, err, fixture.calls)
			}
		})
	}
	service, fixture := newOptimizationFixture(http.MethodPost, "/api/change_hybrid_optimization_depot.php", nil, "", "")
	for _, input := range []*routing.HybridDepotParameters{nil, {}, {ProblemID: "demo"}, {NewDepots: params.NewDepots}} {
		if ok, err := service.AddDepotsToHybridOptimization(input); ok || err == nil {
			t.Fatal("expected an error for incomplete depot parameters")
		}
	}
	if fixture.calls != 0 {
		t.Fatal("incomplete parameters sent a request")
	}
}
