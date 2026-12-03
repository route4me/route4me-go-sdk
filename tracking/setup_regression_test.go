package tracking

import (
	"context"
	"fmt"
	"io/ioutil"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

type setupTransport struct {
	scenario string
	requests int
}

func (transport *setupTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	transport.requests++
	if request.Method != http.MethodGet || request.URL.Host != "example.invalid" ||
		request.URL.Path != "/api.v4/optimization_problem.php" ||
		request.URL.Query().Get("api_key") != "offline-test-key" {
		return nil, fmt.Errorf("unexpected offline setup request")
	}

	status, body := http.StatusOK, ""
	switch transport.requests {
	case 1:
		if request.URL.Query().Get("limit") != "1" || request.URL.Query().Get("optimization_problem_id") != "" {
			return nil, fmt.Errorf("unexpected optimization list query")
		}
		body = `{"optimizations":[{"optimization_problem_id":"offline-optimization"}]}`
	case 2:
		if request.URL.Query().Get("optimization_problem_id") != "offline-optimization" {
			return nil, fmt.Errorf("unexpected optimization detail query")
		}
		switch transport.scenario {
		case "detail error":
			status = http.StatusServiceUnavailable
			body = `{"errors":["offline detail request failed"]}`
		case "empty routes":
			body = `{"routes":[]}`
		default:
			return nil, fmt.Errorf("unknown offline setup scenario")
		}
	default:
		return nil, fmt.Errorf("request continued after optimization setup")
	}
	return &http.Response{
		StatusCode: status,
		Header:     make(http.Header),
		Body:       ioutil.NopCloser(strings.NewReader(body)),
		Request:    request,
	}, nil
}

func TestOptimizationSetupRegression(t *testing.T) {
	// Both the parent and child use only this in-memory transport.
	transport := &setupTransport{scenario: os.Getenv("ROUTE4ME_SETUP_SCENARIO")}
	originalClient := *client
	client.APIKey = "offline-test-key"
	client.BaseURL = "https://example.invalid"
	client.Client = &http.Client{Transport: transport}
	defer func() { *client = originalClient }()

	if name := os.Getenv("ROUTE4ME_SETUP_TEST"); name != "" {
		defer func() { fmt.Printf("offline setup requests: %d\n", transport.requests) }()
		switch name {
		case "TestIntegrationSetGPS":
			TestIntegrationSetGPS(t)
		case "TestIntegrationGetLastLocation":
			TestIntegrationGetLastLocation(t)
		case "TestIntegrationGetDeviceLocationHistory":
			TestIntegrationGetDeviceLocationHistory(t)
		default:
			t.Fatalf("unknown offline setup test %q", name)
		}
		return
	}

	for _, name := range []string{"TestIntegrationSetGPS", "TestIntegrationGetLastLocation", "TestIntegrationGetDeviceLocationHistory"} {
		for _, scenario := range []string{"detail error", "empty routes"} {
			t.Run(name+"/"+scenario, func(t *testing.T) {
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()
				command := exec.CommandContext(ctx, os.Args[0],
					"-test.run=^TestOptimizationSetupRegression$", "-test.short=false", "-test.v", "-test.timeout=5s")
				command.Env = append(os.Environ(), "ROUTE4ME_SETUP_TEST="+name, "ROUTE4ME_SETUP_SCENARIO="+scenario)
				output, err := command.CombinedOutput()
				result := string(output)
				if !strings.Contains(result, "offline setup requests: 2\n") {
					t.Fatalf("expected list and detail requests, got:\n%s", result)
				}
				if scenario == "detail error" {
					exitError, ok := err.(*exec.ExitError)
					if !ok || exitError.ExitCode() != 1 ||
						!strings.Contains(result, "--- FAIL: TestOptimizationSetupRegression") ||
						!strings.Contains(result, "Error occurred while retrieving optimization: offline detail request failed") ||
						strings.Contains(result, "--- SKIP:") {
						t.Fatalf("setup failure was not reported as a test failure: %v\n%s", err, result)
					}
				} else if err != nil || !strings.Contains(result, "--- SKIP: TestOptimizationSetupRegression") ||
					!strings.Contains(result, "Not enough routes to test activity stream") {
					t.Fatalf("successful empty setup was not skipped: %v\n%s", err, result)
				}
			})
		}
	}
}
