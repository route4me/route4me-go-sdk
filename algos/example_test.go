package algos_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"time"

	"github.com/route4me/route4me-go-sdk/algos"
)

type algorithmFixture struct {
	status       int
	body         string
	transportErr error
	responseBody io.ReadCloser
	calls        int
}

// RoundTrip verifies the complete request and never delegates to a network
// transport. All credentials and responses in these examples are synthetic.
func (fixture *algorithmFixture) RoundTrip(request *http.Request) (*http.Response, error) {
	fixture.calls++
	if request.Body != nil {
		defer request.Body.Close()
	}
	if fixture.calls != 1 || request.Method != http.MethodGet ||
		request.URL.Scheme != "https" || request.URL.Host != "example.invalid" ||
		request.URL.EscapedPath() != "/api/v1/algos/" ||
		!reflect.DeepEqual(request.URL.Query(), url.Values{"api_key": {"example-key"}, "format": {"json"}}) ||
		(request.Body != nil && request.Body != http.NoBody) {
		return nil, errors.New("unexpected algorithm request")
	}
	if fixture.transportErr != nil {
		return nil, fixture.transportErr
	}
	body := fixture.responseBody
	if body == nil {
		body = io.NopCloser(strings.NewReader(fixture.body))
	}
	return &http.Response{StatusCode: fixture.status, Body: body, Request: request}, nil
}

func newAlgorithmFixture(body string) (*algos.Service, *algorithmFixture) {
	fixture := &algorithmFixture{status: http.StatusOK, body: body}
	service := algos.NewServiceWithOptions("example-key", time.Second, "https://example.invalid")
	service.Client.Client.Transport = fixture
	return service, fixture
}

func ExampleService_GetAll() {
	// For account requests, create the service with algos.NewService(apiKey).
	service, _ := newAlgorithmFixture(`{"data":[{"algo_id":"00000000000000000000000000000001","algo_name":"example_detection","algo_params":{"precision":0.001},"created_at":1700000000,"detection_type":0}]}`)
	items, err := service.GetAll()
	if err != nil {
		fmt.Println("Algorithm listing failed:", err)
		return
	}
	for _, algorithm := range items {
		var precision float64
		if err := json.Unmarshal(algorithm.Parameters["precision"], &precision); err != nil {
			fmt.Println("Precision decoding failed:", err)
			return
		}
		fmt.Printf("%s: precision %.3f\n", algorithm.Name, precision)
	}
	// Output: example_detection: precision 0.001
}
