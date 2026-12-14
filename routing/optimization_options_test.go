package routing_test

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/routing"
)

func TestOptimizationUpdateFlags(t *testing.T) {
	on, off := true, false
	for _, test := range []struct {
		name                   string
		reoptimize, directions *bool
		want                   url.Values
	}{
		{"omitted", nil, nil, url.Values{}},
		{"explicit false", &off, &off, url.Values{"reoptimize": {"0"}, "show_directions": {"0"}}},
		{"directions only", nil, &off, url.Values{"show_directions": {"0"}}},
		{"mixed", &off, &on, url.Values{"reoptimize": {"0"}, "show_directions": {"1"}}},
		{"reoptimize", &on, nil, url.Values{"reoptimize": {"1"}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			test.want.Set("optimization_problem_id", "demo +&/")
			service, fixture := newOptimizationFixture(http.MethodPut, "/api.v4/optimization_problem.php", test.want,
				`{"parameters":{"route_name":"Morning"},"addresses":[{"address":"Depot"}]}`,
				`{"optimization_problem_id":"updated"}`)
			result, err := service.UpdateOptimizationWithOptions(routing.OptimizationUpdateOptions{
				ProblemID: "demo +&/", Reoptimize: test.reoptimize, ShowDirections: test.directions,
				Parameters: &routing.RouteParameters{Name: "Morning"},
				Addresses:  []*routing.Address{{AddressString: "Depot"}},
			})
			if err != nil || result == nil || result.ProblemID != "updated" || fixture.calls != 1 || !on || off {
				t.Fatalf("result = %#v, calls = %d, error = %v", result, fixture.calls, err)
			}
		})
	}
}

func TestOptimizationUpdateLegacyOmissionAndErrors(t *testing.T) {
	service, fixture := newOptimizationFixture(http.MethodPut, "/api.v4/optimization_problem.php",
		url.Values{"optimization_problem_id": {"demo"}}, "{}", "{}")
	if _, err := service.UpdateOptimization(&routing.OptimizationParameters{ProblemID: "demo"}); err != nil || fixture.calls != 1 {
		t.Fatalf("legacy update sent unexpected flags: %v", err)
	}
	if result, err := service.UpdateOptimizationWithOptions(routing.OptimizationUpdateOptions{}); err == nil || result != nil || fixture.calls != 1 {
		t.Fatal("missing problem ID should fail before transport")
	}
	fixture.status, fixture.response = http.StatusServiceUnavailable, "unavailable"
	if _, err := service.UpdateOptimizationWithOptions(routing.OptimizationUpdateOptions{ProblemID: "demo"}); err != route4me.InvalidStatusCode || fixture.calls != 2 {
		t.Fatalf("unexpected status error or request count: %v", err)
	}
}
