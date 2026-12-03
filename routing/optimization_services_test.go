package routing_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"reflect"
	"testing"

	"github.com/route4me/route4me-go-sdk/routing"
	"github.com/route4me/route4me-go-sdk/utils"
)

func TestOptimizationServicesErrors(t *testing.T) {
	operations := []struct {
		name, method, path, body string
		query                    url.Values
		call                     func(*routing.Service) error
	}{
		{
			name: "route ID", method: http.MethodGet, path: "/api.v4/optimization_problem.php",
			query: url.Values{"optimization_problem_id": []string{"demo"}, "wait_for_final_state": []string{"1"}},
			call: func(service *routing.Service) error {
				_, err := service.GetRouteID("demo")
				return err
			},
		},
		{
			name: "hybrid", method: http.MethodGet, path: "/api.v4/hybrid_date_optimization.php",
			query: url.Values{"target_date_string": []string{"2026-12-03"}},
			call: func(service *routing.Service) error {
				_, err := service.GetHybridOptimization(&routing.HybridOptimizationParameters{TargetDateString: "2026-12-03"})
				return err
			},
		},
		{
			name: "prediction", method: http.MethodPost, path: "/api.v4/predict-optimization-time.php", body: `{}`,
			call: func(service *routing.Service) error {
				_, err := service.PredictOptimizationTime(&routing.OptimizationParameters{})
				return err
			},
		},
		{
			name: "destination", method: http.MethodPut, path: "/api.v4/optimization_problem.php",
			query: url.Values{"optimization_problem_id": []string{"demo"}, "route_destination_id": []string{"7"}},
			body:  `{"optimization_problem_id":"demo","route_destination_id":7}`,
			call: func(service *routing.Service) error {
				_, err := service.UpdateOptimizationDestination(&routing.Address{OptimizationProblemID: "demo", RouteDestinationID: "7"})
				return err
			},
		},
	}
	transportErr := errors.New("example transport unavailable")
	for _, operation := range operations {
		for _, failure := range []string{"transport", "http", "invalid JSON"} {
			t.Run(operation.name+"/"+failure, func(t *testing.T) {
				service, fixture := newOptimizationFixture(operation.method, operation.path, operation.query, operation.body, "{")
				switch failure {
				case "transport":
					fixture.transportErr = transportErr
				case "http":
					fixture.status = http.StatusBadRequest
					fixture.response = `{"errors":["not available"]}`
				}
				err := operation.call(service)
				if err == nil || fixture.calls != 1 {
					t.Fatalf("calls = %d, error = %v", fixture.calls, err)
				}
				switch failure {
				case "transport":
					if !errors.Is(err, transportErr) {
						t.Fatalf("transport error was lost: %v", err)
					}
				case "http":
					if err.Error() != "not available" {
						t.Fatalf("API error was lost: %v", err)
					}
				case "invalid JSON":
					var syntaxErr *json.SyntaxError
					if !errors.As(err, &syntaxErr) {
						t.Fatalf("expected JSON syntax error, got %v", err)
					}
				}
			})
		}
	}
}

func TestOptimizationServicesGetRouteID(t *testing.T) {
	for _, test := range []struct {
		name, response, wantID, wantError string
	}{
		{"first route", `{"routes":[{"route_id":"first"},{"route_id":"second"}]}`, "first", ""},
		{"empty routes", `{"routes":[]}`, "", "Could not find requested route"},
		{"null routes", `{"routes":null}`, "", "Could not find requested route"},
		{"missing routes", `{}`, "", "Could not find requested route"},
	} {
		t.Run(test.name, func(t *testing.T) {
			service, fixture := newOptimizationFixture(http.MethodGet, "/api.v4/optimization_problem.php",
				url.Values{"optimization_problem_id": []string{"demo"}, "wait_for_final_state": []string{"1"}},
				"", test.response)
			routeID, err := service.GetRouteID("demo")
			if fixture.calls != 1 || routeID != test.wantID {
				t.Fatalf("calls = %d, route ID = %q, error = %v", fixture.calls, routeID, err)
			}
			if test.wantError == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || err.Error() != test.wantError {
				t.Fatalf("expected error %q, got %v", test.wantError, err)
			}
		})
	}
}

func TestOptimizationServicesRequiredInput(t *testing.T) {
	service, fixture := newOptimizationFixture("", "", nil, "", "")
	checks := []func() error{
		func() error { _, err := service.GetHybridOptimization(nil); return err },
		func() error { _, err := service.PredictOptimizationTime(nil); return err },
		func() error { _, err := service.UpdateOptimizationDestination(nil); return err },
		func() error {
			_, err := service.UpdateOptimizationDestination(&routing.Address{RouteDestinationID: "7"})
			return err
		},
		func() error {
			_, err := service.UpdateOptimizationDestination(&routing.Address{OptimizationProblemID: "demo"})
			return err
		},
	}
	for i, check := range checks {
		if err := check(); err == nil {
			t.Errorf("input check %d returned no error", i)
		}
	}
	if fixture.calls != 0 {
		t.Fatalf("invalid input sent %d requests", fixture.calls)
	}
}

func TestOptimizationServicesPredictionValues(t *testing.T) {
	service, _ := newOptimizationFixture(http.MethodPost, "/api.v4/predict-optimization-time.php", nil, `{}`,
		`{"time-prediction":[{"model":"matrix","value":0,"unit":"seconds"},{"model":"optimization","value":null},{"model":"direction"}]}`)
	prediction, err := service.PredictOptimizationTime(&routing.OptimizationParameters{})
	if err != nil {
		t.Fatal(err)
	}
	if len(prediction.TimePrediction) != 3 {
		t.Fatalf("predictions = %+v", prediction.TimePrediction)
	}
	stages := prediction.TimePrediction
	if stages[0].Value == nil || *stages[0].Value != 0 || stages[0].Unit != "seconds" ||
		stages[1].Value != nil || stages[2].Value != nil {
		t.Fatalf("zero and unavailable predictions were not preserved: %+v", stages)
	}
}

func TestOptimizationServicesHybridOffset(t *testing.T) {
	offset := -240
	service, _ := newOptimizationFixture(http.MethodGet, "/api.v4/hybrid_date_optimization.php",
		url.Values{"target_date_string": []string{"2026-12-03"}, "timezone_offset_minutes": []string{"-240"}},
		"", `{"optimization_problem_id":"hybrid-demo"}`)
	optimization, err := service.GetHybridOptimization(&routing.HybridOptimizationParameters{
		TargetDateString:      "2026-12-03",
		TimezoneOffsetMinutes: &offset,
	})
	if err != nil || optimization.ProblemID != "hybrid-demo" {
		t.Fatalf("optimization = %+v, error = %v", optimization, err)
	}
}

func TestOptimizationServicesMissingDestination(t *testing.T) {
	service, _ := newOptimizationFixture(http.MethodPut, "/api.v4/optimization_problem.php",
		url.Values{"optimization_problem_id": []string{"demo"}, "route_destination_id": []string{"7"}},
		`{"optimization_problem_id":"demo","route_destination_id":7,"alias":"Original"}`,
		`{"addresses":[{"route_destination_id":6,"alias":"Other"}]}`)
	input := &routing.Address{OptimizationProblemID: "demo", RouteDestinationID: "7", Alias: "Original"}
	original := *input
	address, err := service.UpdateOptimizationDestination(input)
	if address != nil || !errors.Is(err, utils.ErrOperationFailed) {
		t.Fatalf("address = %+v, error = %v", address, err)
	}
	if !reflect.DeepEqual(*input, original) {
		t.Fatal("destination input was changed")
	}
}
