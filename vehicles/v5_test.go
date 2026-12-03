package vehicles_test

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/vehicles"
)

func TestV5VehiclesFieldsAndList(t *testing.T) {
	service, fixture := newV5VehicleFixture(http.MethodGet, "", url.Values{"show": []string{"all"}, "search_query": []string{"van +&?"}}, "",
		`{"results":[{"vehicle_id":"van-1","member_id":42,"vehicle_reg_state_id":5,"vehicle_model_year":2026,"vehicle_cost_new":0,"purchased_new":false,"is_deleted":false,"vehicle_profile_id":"17","fuel_consumption_city":12.5,"is_operational":true}]}`)
	items, err := service.List(&vehicles.V5VehicleQuery{Show: "all", SearchQuery: "van +&?"})
	if err != nil || len(items) != 1 || fixture.calls != 1 {
		t.Fatalf("list length = %d, error = %v", len(items), err)
	}
	got := items[0]
	if got.ID != "van-1" || got.MemberID == nil || *got.MemberID != 42 || got.RegStateID == nil || *got.RegStateID != 5 || got.ModelYear == nil || *got.ModelYear != 2026 || got.ProfileID == nil || *got.ProfileID != "17" || got.CostNew == nil || *got.CostNew != 0 || got.PurchasedNew == nil || *got.PurchasedNew || got.FuelConsumptionCity == nil || *got.FuelConsumptionCity != 12.5 || got.IsOperational == nil || !*got.IsOperational {
		t.Fatal("v5 field types or explicit zero values were lost")
	}
	for _, response := range []string{`{"results":[]}`, `{"results":null}`} {
		service, _ = newV5VehicleFixture(http.MethodGet, "", nil, "", response)
		items, err = service.List(nil)
		if err != nil || len(items) != 0 {
			t.Fatalf("empty list: %v", err)
		}
	}
}

func TestV5VehiclesOptionalPayload(t *testing.T) {
	empty, zero, disabled := "", 0.0, false
	input := &vehicles.V5Vehicle{Alias: &empty, CostNew: &zero, IsOperational: &disabled}
	original := *input
	for _, method := range []string{http.MethodPost, http.MethodPatch} {
		for _, populated := range []bool{false, true} {
			path, body, value := "", `{}`, &vehicles.V5Vehicle{}
			if method == http.MethodPatch {
				path = "/van-1"
			}
			if populated {
				body, value = `{"vehicle_alias":"","vehicle_cost_new":0,"is_operational":false}`, input
			}
			service, fixture := newV5VehicleFixture(method, path, nil, body, `{"vehicle_id":"van-1"}`)
			var got *vehicles.V5Vehicle
			var err error
			if method == http.MethodPost {
				got, err = service.Create(value)
			} else {
				got, err = service.Update("van-1", value)
			}
			if err != nil || got == nil || got.ID != "van-1" || fixture.calls != 1 {
				t.Fatalf("%s response = %v, error = %v", method, got, err)
			}
		}
	}
	if !reflect.DeepEqual(*input, original) {
		t.Fatal("input vehicle was mutated")
	}
}

func TestV5VehiclesIDsAndRequiredInput(t *testing.T) {
	service, fixture := newV5VehicleFixture(http.MethodGet, "/van%2F1%20%3F%23", nil, "", `{"vehicle_id":"van/1 ?#"}`)
	got, err := service.Get("van/1 ?#")
	if err != nil || got.ID != "van/1 ?#" || fixture.calls != 1 {
		t.Fatalf("escaped ID error = %v", err)
	}
	service, fixture = newV5VehicleFixture("", "", nil, "", "")
	for _, id := range []string{"", ".", ".."} {
		if _, err := service.Get(id); err == nil {
			t.Error("Get accepted invalid ID")
		}
		if _, err := service.Update(id, &vehicles.V5Vehicle{}); err == nil {
			t.Error("Update accepted invalid ID")
		}
		if _, err := service.Delete(id); err == nil {
			t.Error("Delete accepted invalid ID")
		}
	}
	if _, err := service.Create(nil); err == nil {
		t.Error("Create accepted nil input")
	}
	if _, err := service.Update("van-1", nil); err == nil {
		t.Error("Update accepted nil input")
	}
	if fixture.calls != 0 {
		t.Fatal("invalid input sent a request")
	}
}

type v5VehicleObservedBody struct {
	reader io.Reader
	closed bool
}

func (body *v5VehicleObservedBody) Read(data []byte) (int, error) { return body.reader.Read(data) }
func (body *v5VehicleObservedBody) Close() error                  { body.closed = true; return nil }

type v5VehicleReadFailure struct{}

func (v5VehicleReadFailure) Read(data []byte) (int, error) {
	return copy(data, "{"), io.ErrUnexpectedEOF
}

func TestV5VehiclesErrors(t *testing.T) {
	transportErr := errors.New("synthetic vehicle transport failure")
	for _, test := range []struct {
		name        string
		status      int
		body        string
		readFailure bool
	}{
		{"transport", 0, "", false},
		{"HTTP", http.StatusNotAcceptable, `{"error":"synthetic rejection"}`, false},
		{"undocumented success status", http.StatusCreated, `{"vehicle_id":"van-1"}`, false},
		{"JSON", http.StatusOK, `{`, false},
		{"read", http.StatusOK, "", true},
		{"HTTP read", http.StatusBadGateway, "", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			service, fixture := newV5VehicleFixture(http.MethodGet, "/van-1", nil, "", test.body)
			fixture.status = test.status
			body := &v5VehicleObservedBody{reader: strings.NewReader(test.body)}
			fixture.responseBody = body
			if test.readFailure {
				body.reader = v5VehicleReadFailure{}
			}
			if test.name == "transport" {
				fixture.transportErr = transportErr
			}
			vehicle, err := service.Get("van-1")
			if vehicle != nil || err == nil || fixture.calls != 1 {
				t.Fatalf("unexpected failure result: %v, %v", vehicle, err)
			}
			if test.name != "transport" && !body.closed {
				t.Fatal("response body was not closed")
			}
			switch {
			case test.name == "transport":
				if !errors.Is(err, transportErr) {
					t.Fatalf("transport error lost: %v", err)
				}
			case test.readFailure:
				if !errors.Is(err, io.ErrUnexpectedEOF) {
					t.Fatalf("read error lost: %v", err)
				}
			case test.name == "JSON":
				var syntaxErr *json.SyntaxError
				if !errors.As(err, &syntaxErr) {
					t.Fatalf("JSON error lost: %v", err)
				}
			default:
				var statusErr *vehicles.HTTPError
				if !errors.Is(err, route4me.InvalidStatusCode) || !errors.As(err, &statusErr) || statusErr.StatusCode != test.status || string(statusErr.Body) != test.body {
					t.Fatalf("HTTP status/body lost: %v", err)
				}
			}
		})
	}
}
