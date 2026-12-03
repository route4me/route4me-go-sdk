package algos_test

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/algos"
)

func TestSystemAlgosConstructors(t *testing.T) {
	service := algos.NewService("example-key")
	if service.Client.APIKey != "example-key" || service.Client.BaseURL != "https://oa.route4me.com" || service.Client.Client.Timeout != route4me.DefaultTimeout {
		t.Fatal("default service settings changed")
	}
	service = algos.NewServiceWithOptions("custom-key", 7*time.Second, "https://example.invalid/custom")
	if service.Client.APIKey != "custom-key" || service.Client.BaseURL != "https://example.invalid/custom" || service.Client.Client.Timeout != 7*time.Second {
		t.Fatal("custom service settings were lost")
	}
}

type observedAlgorithmBody struct {
	io.Reader
	closed bool
}

func (body *observedAlgorithmBody) Close() error {
	body.closed = true
	return nil
}

func TestSystemAlgosRequestAndDecoding(t *testing.T) {
	const payload = `{"data":[{"algo_id":"00000000000000000000000000000001","algo_name":"example_detection","algo_params":{"precision":0.001,"large":9007199254740993,"future":{"enabled":false}},"created_at":9007199254740993,"detection_type":0},{"algo_id":"00000000000000000000000000000002","algo_name":"another_detection","algo_params":{},"created_at":0,"detection_type":2}]}`
	service, fixture := newAlgorithmFixture(payload)
	body := &observedAlgorithmBody{Reader: strings.NewReader(payload)}
	fixture.responseBody = body
	items, err := service.GetAll()
	if err != nil || len(items) != 2 || fixture.calls != 1 || !body.closed {
		t.Fatalf("GetAll returned %d items, %v after %d requests; body closed=%t", len(items), err, fixture.calls, body.closed)
	}
	first := items[0]
	if first.ID != "00000000000000000000000000000001" || first.Name != "example_detection" || first.CreatedAt != 9007199254740993 || first.DetectionType != 0 ||
		string(first.Parameters["precision"]) != "0.001" || string(first.Parameters["large"]) != "9007199254740993" || string(first.Parameters["future"]) != `{"enabled":false}` {
		t.Fatal("algorithm fields or parameter JSON were lost")
	}
	second := items[1]
	if second.ID != "00000000000000000000000000000002" || second.Name != "another_detection" || second.CreatedAt != 0 || second.DetectionType != 2 || second.Parameters == nil || len(second.Parameters) != 0 {
		t.Fatal("second algorithm fields were lost")
	}
}

func TestSystemAlgosEmpty(t *testing.T) {
	for _, tc := range []struct {
		body    string
		wantNil bool
	}{
		{`{"data":[]}`, false},
		{`{"data":null}`, true},
		{`{}`, true},
	} {
		service, fixture := newAlgorithmFixture(tc.body)
		items, err := service.GetAll()
		if err != nil || len(items) != 0 || (items == nil) != tc.wantNil || fixture.calls != 1 {
			t.Fatalf("empty directory returned %v", err)
		}
	}
}

type brokenAlgorithmBody struct{}

func (brokenAlgorithmBody) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestSystemAlgosErrors(t *testing.T) {
	transportErr := errors.New("synthetic algorithm transport failure")
	for _, tc := range []struct {
		name    string
		status  int
		body    string
		want    error
		message string
	}{
		{"transport", 0, "", transportErr, ""},
		{"HTTP", http.StatusServiceUnavailable, "unavailable", route4me.InvalidStatusCode, ""},
		{"API error", http.StatusForbidden, `{"errors":["directory unavailable","try later"]}`, nil, "directory unavailable,try later"},
		{"created", http.StatusCreated, `{"data":[]}`, route4me.InvalidStatusCode, ""},
		{"no content", http.StatusNoContent, "", route4me.InvalidStatusCode, ""},
		{"JSON", http.StatusOK, `{"data":`, nil, ""},
		{"read", http.StatusOK, "", io.ErrUnexpectedEOF, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service, fixture := newAlgorithmFixture(tc.body)
			fixture.status = tc.status
			body := &observedAlgorithmBody{Reader: strings.NewReader(tc.body)}
			fixture.responseBody = body
			if tc.name == "transport" {
				fixture.transportErr = transportErr
			}
			if tc.name == "read" {
				body.Reader = io.MultiReader(strings.NewReader("partial"), brokenAlgorithmBody{})
			}
			items, err := service.GetAll()
			if err == nil || len(items) != 0 || fixture.calls != 1 {
				t.Fatalf("unexpected failure result: %v", err)
			}
			if tc.name != "transport" && !body.closed {
				t.Fatal("response body was not closed")
			}
			if tc.want != nil && !errors.Is(err, tc.want) {
				t.Fatalf("error = %v, want %v", err, tc.want)
			}
			if tc.message != "" && err.Error() != tc.message {
				t.Fatalf("API error = %v, want %s", err, tc.message)
			}
			if tc.name == "JSON" {
				var syntaxErr *json.SyntaxError
				if !errors.As(err, &syntaxErr) {
					t.Fatalf("JSON error changed: %v", err)
				}
			}
		})
	}
}
