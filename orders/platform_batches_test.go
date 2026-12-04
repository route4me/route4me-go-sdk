package orders_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/orders"
)

type batchResult struct {
	ack     *orders.PlatformBatchStatus
	records []orders.PlatformOrderFields
}

type batchCase struct {
	name, method, suffix, payload string
	query                         url.Values
	call                          func(*orders.V5Service) (batchResult, error)
}

func batchCases() []batchCase {
	data := orders.PlatformOrderFields{"address_alias": json.RawMessage(`"synthetic"`)}
	return []batchCase{
		{"create", http.MethodPost, "/batch-create", `{"data":[{"address_alias":"synthetic"}]}`, nil, func(s *orders.V5Service) (batchResult, error) {
			r, err := s.BatchCreatePlatformOrders([]orders.PlatformOrderFields{data}, nil)
			return batchResult{ack: r}, err
		}},
		{"update", http.MethodPost, "/batch-update", `{"order_ids":["9007199254740993","opaque /?"],"data":{"address_alias":"synthetic"}}`, nil, func(s *orders.V5Service) (batchResult, error) {
			r, err := s.BatchUpdatePlatformOrders(&orders.PlatformBatchUpdateRequest{OrderIDs: []string{"9007199254740993", "opaque /?"}, Data: data})
			return batchResult{records: r}, err
		}},
		{"delete", http.MethodPost, "/batch-delete", `{"order_ids":["9007199254740993","opaque /?"]}`, nil, func(s *orders.V5Service) (batchResult, error) {
			r, err := s.BatchDeletePlatformOrders([]string{"9007199254740993", "opaque /?"})
			return batchResult{ack: r}, err
		}},
		{"filter", http.MethodPut, "/batch-update/filter", `{"data":{"address_alias":"synthetic"}}`, nil, func(s *orders.V5Service) (batchResult, error) {
			r, err := s.BatchUpdatePlatformOrdersByFilters(&orders.PlatformBatchFilterRequest{Data: data}, nil)
			return batchResult{ack: r}, err
		}},
	}
}

type batchFixture struct {
	service *orders.V5Service
	body    *updatesBody
	calls   int
	err     error
}

// A strict synthetic transport handles every request without network delegation.
func newBatchFixture(baseURL string, tc batchCase, status int, response io.Reader) *batchFixture {
	const key = "synthetic +&? key"
	f := &batchFixture{body: &updatesBody{Reader: response}}
	if baseURL == "" {
		f.service = orders.NewV5Service(key)
		baseURL = orders.V5BaseURL
	} else {
		f.service = orders.NewV5ServiceWithOptions(key, 9*time.Second, baseURL)
	}
	base, err := url.Parse(baseURL)
	if err != nil {
		panic(err)
	}
	query := url.Values{"api_key": {key}}
	for name, values := range tc.query {
		query[name] = append([]string(nil), values...)
	}
	f.service.Client.Client.Transport = exampleTransport(func(request *http.Request) (*http.Response, error) {
		f.calls++
		if request.Body == nil {
			return nil, errors.New("missing batch body")
		}
		defer request.Body.Close()
		body, err := io.ReadAll(request.Body)
		if err != nil || string(body) != tc.payload || request.ContentLength != int64(len(body)) || request.GetBody != nil ||
			f.calls != 1 || request.Method != tc.method || request.URL.Scheme != base.Scheme || request.URL.Host != base.Host ||
			request.URL.EscapedPath() != base.EscapedPath()+"/api/v5.0/orders-platform"+tc.suffix || !reflect.DeepEqual(request.URL.Query(), query) || request.URL.RawQuery != query.Encode() ||
			request.Header.Get("Content-Type") != "application/json" || request.Header.Get("Accept") != "application/json" || request.Header.Get("Authorization") != "" {
			return nil, errors.New("unexpected batch request")
		}
		if f.err != nil {
			return nil, f.err
		}
		return &http.Response{StatusCode: status, Body: f.body, Header: http.Header{"Location": {"https://example.invalid/never-follow"}}, Request: request}, nil
	})
	return f
}

func TestOrderPlatformBatchesRequests(t *testing.T) {
	key, empty := "synthetic organization +&?", ""
	data := orders.PlatformOrderFields{"member_id": json.RawMessage("1844674407370955161600000"), "is_pending": json.RawMessage("false"), "service_time": json.RawMessage("0"), "address_alias": json.RawMessage(`""`), "custom_data": json.RawMessage(`{"clear":null,"values":[]}`)}
	dataJSON := `{"address_alias":"","custom_data":{"clear":null,"values":[]},"is_pending":false,"member_id":1844674407370955161600000,"service_time":0}`
	criteria := orders.PlatformSearchFields{"only_geocoded": json.RawMessage("false"), "order_ids": json.RawMessage(`[]`)}
	search := orders.PlatformSearchFields{"query": json.RawMessage(`""`)}
	emptyCriteria := orders.PlatformSearchFields{}
	ids := []string{"opaque /?", "9007199254740993", "opaque /?"}
	cases := append(batchCases(), []batchCase{
		{"create-query-key", http.MethodPost, "/batch-create", `{"data":[` + dataJSON + `,{}]}`, url.Values{"organization_api_key": {key}}, func(s *orders.V5Service) (batchResult, error) {
			r, err := s.BatchCreatePlatformOrders([]orders.PlatformOrderFields{data, {}}, &orders.PlatformBatchOptions{OrganizationAPIKey: &key})
			return batchResult{ack: r}, err
		}},
		{"create-empty-key", http.MethodPost, "/batch-create", `{"data":[{}]}`, url.Values{"organization_api_key": {""}}, func(s *orders.V5Service) (batchResult, error) {
			r, err := s.BatchCreatePlatformOrders([]orders.PlatformOrderFields{{}}, &orders.PlatformBatchOptions{OrganizationAPIKey: &empty})
			return batchResult{ack: r}, err
		}},
		{"update-body-key", http.MethodPost, "/batch-update", `{"order_ids":["opaque /?","9007199254740993","opaque /?"],"data":` + dataJSON + `,"organization_api_key":"synthetic organization +\u0026?"}`, nil, func(s *orders.V5Service) (batchResult, error) {
			r, err := s.BatchUpdatePlatformOrders(&orders.PlatformBatchUpdateRequest{OrderIDs: ids, Data: data, OrganizationAPIKey: &key})
			return batchResult{records: r}, err
		}},
		{"update-empty-body-key", http.MethodPost, "/batch-update", `{"order_ids":[""],"data":{},"organization_api_key":""}`, nil, func(s *orders.V5Service) (batchResult, error) {
			r, err := s.BatchUpdatePlatformOrders(&orders.PlatformBatchUpdateRequest{OrderIDs: []string{""}, Data: orders.PlatformOrderFields{}, OrganizationAPIKey: &empty})
			return batchResult{records: r}, err
		}},
		{"delete-order", http.MethodPost, "/batch-delete", `{"order_ids":["opaque /?","9007199254740993","opaque /?"]}`, nil, func(s *orders.V5Service) (batchResult, error) {
			r, err := s.BatchDeletePlatformOrders(ids)
			return batchResult{ack: r}, err
		}},
		{"filter-query-key", http.MethodPut, "/batch-update/filter", `{"data":` + dataJSON + `,"search":{"query":""},"filters":{"only_geocoded":false,"order_ids":[]}}`, url.Values{"organization_api_key": {key}}, func(s *orders.V5Service) (batchResult, error) {
			r, err := s.BatchUpdatePlatformOrdersByFilters(&orders.PlatformBatchFilterRequest{Data: data, Search: &search, Filters: &criteria}, &orders.PlatformBatchOptions{OrganizationAPIKey: &key})
			return batchResult{ack: r}, err
		}},
		{"filter-empty-criteria", http.MethodPut, "/batch-update/filter", `{"data":{},"search":{},"filters":{}}`, url.Values{"organization_api_key": {""}}, func(s *orders.V5Service) (batchResult, error) {
			r, err := s.BatchUpdatePlatformOrdersByFilters(&orders.PlatformBatchFilterRequest{Data: orders.PlatformOrderFields{}, Search: &emptyCriteria, Filters: &emptyCriteria}, &orders.PlatformBatchOptions{OrganizationAPIKey: &empty})
			return batchResult{ack: r}, err
		}},
	}...)
	beforeData, _ := json.Marshal(data)
	beforeCriteria, _ := json.Marshal(criteria)
	for _, baseURL := range []string{"", "https://example.invalid/custom"} {
		for _, tc := range cases {
			t.Run(tc.name+baseURL, func(t *testing.T) {
				response := `{"status":true,"async":true}`
				if tc.suffix == "/batch-update" {
					response = `[]`
				}
				f := newBatchFixture(baseURL, tc, 200, strings.NewReader(response))
				client, transport := f.service.Client.Client, f.service.Client.Client.Transport
				client.CheckRedirect = func(*http.Request, []*http.Request) error { return nil }
				redirect := reflect.ValueOf(client.CheckRedirect).Pointer()
				result, err := tc.call(f.service)
				if err != nil || result.ack == nil && result.records == nil || f.calls != 1 || !f.body.closed {
					t.Fatalf("batch request failed: %v", err)
				}
				timeout := 9 * time.Second
				if baseURL == "" {
					timeout = route4me.DefaultTimeout
				}
				if f.service.Client.Client != client || client.Timeout != timeout || reflect.ValueOf(client.Transport).Pointer() != reflect.ValueOf(transport).Pointer() || reflect.ValueOf(client.CheckRedirect).Pointer() != redirect {
					t.Fatal("configured client changed")
				}
			})
		}
	}
	afterData, _ := json.Marshal(data)
	afterCriteria, _ := json.Marshal(criteria)
	if string(beforeData) != string(afterData) || string(beforeCriteria) != string(afterCriteria) || !reflect.DeepEqual(ids, []string{"opaque /?", "9007199254740993", "opaque /?"}) || key != "synthetic organization +&?" {
		t.Fatal("caller input changed")
	}
}

func TestOrderPlatformBatchesResponses(t *testing.T) {
	for _, tc := range batchCases() {
		if tc.suffix == "/batch-update" {
			continue
		}
		for _, data := range []string{`{}`, `{"status":false,"async":false}`, `{"status":true,"async":true,"job":{"id":"synthetic-job","counter":1844674407370955161600000}}`, `{"status":null,"async":null}`, `{"success":1,"status_code":202,"future":{"id":1844674407370955161600000}}`} {
			f := newBatchFixture("https://example.invalid", tc, 202, strings.NewReader(data))
			r, err := tc.call(f.service)
			if err != nil || r.ack == nil || string(r.ack.Raw) != data || f.calls != 1 || !f.body.closed {
				t.Fatalf("acknowledgment changed: %v", err)
			}
			if strings.Contains(data, `"status":false`) && (r.ack.Status == nil || *r.ack.Status || r.ack.Async == nil || *r.ack.Async) {
				t.Fatal("explicit false lost")
			}
			if strings.Contains(data, `"status":true`) && (r.ack.Status == nil || !*r.ack.Status || r.ack.Async == nil || !*r.ack.Async) {
				t.Fatal("explicit true lost")
			}
			if !strings.Contains(data, `"status":false`) && !strings.Contains(data, `"status":true`) && (r.ack.Status != nil || r.ack.Async != nil) {
				t.Fatal("absent/null flags invented")
			}
		}
	}
	tc := batchCases()[1]
	for _, data := range []string{`[]`, `null`, `[{"order_id":"9007199254740993","member_id":1844674407370955161600000,"custom_data":{"value":null}},{"order_id":"second","is_pending":false}]`} {
		f := newBatchFixture("https://example.invalid", tc, 200, strings.NewReader(data))
		r, err := tc.call(f.service)
		if err != nil || f.calls != 1 || !f.body.closed {
			t.Fatalf("order array failed: %v", err)
		}
		if data == `null` && r.records != nil || data == `[]` && (r.records == nil || len(r.records) != 0) {
			t.Fatal("empty/null array changed")
		}
		if len(r.records) == 2 && (string(r.records[0]["member_id"]) != "1844674407370955161600000" || string(r.records[1]["order_id"]) != `"second"` || string(r.records[1]["is_pending"]) != "false") {
			t.Fatal("order fields or order changed")
		}
		if data != `[]` && data != `null` && len(r.records) != 2 {
			t.Fatal("order records lost")
		}
	}
}

func TestOrderPlatformBatchesErrors(t *testing.T) {
	for _, tc := range batchCases() {
		bad := []string{"", `null`, `[]`, `false`, `{"status":"private-invalid"}`, `{"async":1}`, `{`}
		if tc.suffix == "/batch-update" {
			bad = []string{"", `{}`, `false`, `[1]`, `["private-invalid"]`, `[`}
		}
		for _, data := range bad {
			f := newBatchFixture("https://example.invalid", tc, 200, strings.NewReader(data))
			r, err := tc.call(f.service)
			if r.ack != nil || r.records != nil || err == nil || strings.Contains(err.Error(), "private-invalid") || f.calls != 1 || !f.body.closed {
				t.Fatal("invalid response accepted or echoed")
			}
		}
		for _, status := range []int{201, 202, 299, 302, 307, 400, 503} {
			response := `{"status":false}`
			if tc.suffix == "/batch-update" {
				response = `[]`
			}
			f := newBatchFixture("https://example.invalid", tc, status, strings.NewReader(response))
			r, err := tc.call(f.service)
			if f.calls != 1 || !f.body.closed {
				t.Fatal("unexpected follow-up or open body")
			}
			if status < 300 {
				if err != nil {
					t.Fatalf("2xx decode failed: %v", err)
				}
				continue
			}
			var failure *orders.PlatformHTTPError
			if r.ack != nil || r.records != nil || !errors.As(err, &failure) || !errors.Is(err, route4me.InvalidStatusCode) || failure.StatusCode != status || string(failure.Body) != response || strings.Contains(err.Error(), response) {
				t.Fatal("HTTP status/body lost")
			}
		}
		for _, status := range []int{200, 503} {
			f := newBatchFixture("https://example.invalid", tc, status, io.MultiReader(strings.NewReader("partial"), updatesReadError{}))
			r, err := tc.call(f.service)
			if r.ack != nil || r.records != nil || !errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, route4me.InvalidStatusCode) || f.calls != 1 || !f.body.closed {
				t.Fatal("read failure lost or replaced")
			}
		}
		f := newBatchFixture("https://example.invalid", tc, 200, strings.NewReader(""))
		cause := errors.New("synthetic private organization key")
		f.err = cause
		r, err := tc.call(f.service)
		var wrapped *url.Error
		if r.ack != nil || r.records != nil || !errors.Is(err, cause) || !errors.As(err, &wrapped) || strings.Contains(err.Error(), "api_key") || strings.Contains(err.Error(), "organization") || f.calls != 1 {
			t.Fatal("transport cause lost or credentials echoed")
		}
	}
}

func TestOrderPlatformBatchesValidation(t *testing.T) {
	nilCriteria := orders.PlatformSearchFields(nil)
	badData := orders.PlatformOrderFields{"custom_data": json.RawMessage("{")}
	badCriteria := orders.PlatformSearchFields{"query": json.RawMessage("{")}
	cases := []func(*orders.V5Service) (batchResult, error){
		func(s *orders.V5Service) (batchResult, error) {
			r, e := s.BatchCreatePlatformOrders(nil, nil)
			return batchResult{ack: r}, e
		},
		func(s *orders.V5Service) (batchResult, error) {
			r, e := s.BatchCreatePlatformOrders([]orders.PlatformOrderFields{}, nil)
			return batchResult{ack: r}, e
		},
		func(s *orders.V5Service) (batchResult, error) {
			r, e := s.BatchCreatePlatformOrders([]orders.PlatformOrderFields{nil}, nil)
			return batchResult{ack: r}, e
		},
		func(s *orders.V5Service) (batchResult, error) {
			r, e := s.BatchCreatePlatformOrders([]orders.PlatformOrderFields{badData}, nil)
			return batchResult{ack: r}, e
		},
		func(s *orders.V5Service) (batchResult, error) {
			r, e := s.BatchDeletePlatformOrders(nil)
			return batchResult{ack: r}, e
		},
		func(s *orders.V5Service) (batchResult, error) {
			r, e := s.BatchDeletePlatformOrders([]string{})
			return batchResult{ack: r}, e
		},
		func(s *orders.V5Service) (batchResult, error) {
			r, e := s.BatchUpdatePlatformOrders(nil)
			return batchResult{records: r}, e
		},
		func(s *orders.V5Service) (batchResult, error) {
			r, e := s.BatchUpdatePlatformOrders(&orders.PlatformBatchUpdateRequest{Data: orders.PlatformOrderFields{}})
			return batchResult{records: r}, e
		},
		func(s *orders.V5Service) (batchResult, error) {
			r, e := s.BatchUpdatePlatformOrders(&orders.PlatformBatchUpdateRequest{OrderIDs: []string{"id"}})
			return batchResult{records: r}, e
		},
		func(s *orders.V5Service) (batchResult, error) {
			r, e := s.BatchUpdatePlatformOrders(&orders.PlatformBatchUpdateRequest{OrderIDs: []string{"id"}, Data: badData})
			return batchResult{records: r}, e
		},
		func(s *orders.V5Service) (batchResult, error) {
			r, e := s.BatchUpdatePlatformOrdersByFilters(nil, nil)
			return batchResult{ack: r}, e
		},
		func(s *orders.V5Service) (batchResult, error) {
			r, e := s.BatchUpdatePlatformOrdersByFilters(&orders.PlatformBatchFilterRequest{}, nil)
			return batchResult{ack: r}, e
		},
		func(s *orders.V5Service) (batchResult, error) {
			r, e := s.BatchUpdatePlatformOrdersByFilters(&orders.PlatformBatchFilterRequest{Data: badData}, nil)
			return batchResult{ack: r}, e
		},
		func(s *orders.V5Service) (batchResult, error) {
			r, e := s.BatchUpdatePlatformOrdersByFilters(&orders.PlatformBatchFilterRequest{Data: orders.PlatformOrderFields{}, Search: &nilCriteria}, nil)
			return batchResult{ack: r}, e
		},
		func(s *orders.V5Service) (batchResult, error) {
			r, e := s.BatchUpdatePlatformOrdersByFilters(&orders.PlatformBatchFilterRequest{Data: orders.PlatformOrderFields{}, Filters: &nilCriteria}, nil)
			return batchResult{ack: r}, e
		},
		func(s *orders.V5Service) (batchResult, error) {
			r, e := s.BatchUpdatePlatformOrdersByFilters(&orders.PlatformBatchFilterRequest{Data: orders.PlatformOrderFields{}, Filters: &badCriteria}, nil)
			return batchResult{ack: r}, e
		},
	}
	for i, call := range cases {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			f := newBatchFixture("https://example.invalid", batchCases()[0], 200, strings.NewReader(""))
			r, err := call(f.service)
			if r.ack != nil || r.records != nil || err == nil || f.calls != 0 {
				t.Fatal("invalid request reached transport")
			}
		})
	}
}
