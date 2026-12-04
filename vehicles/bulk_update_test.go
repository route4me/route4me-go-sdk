package vehicles_test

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
	"github.com/route4me/route4me-go-sdk/vehicles"
)

// A strict in-memory response with no provider delegation or follow-up calls.
func newBulkUpdateFixture(baseURL, expectedBody, response string) (*vehicles.V5Service, *bulkFixture) {
	const key = "synthetic +&? key"
	var service *vehicles.V5Service
	if baseURL == "" {
		service = vehicles.NewV5Service(key)
		baseURL = "https://wh.route4me.com/modules"
	} else {
		service = vehicles.NewV5ServiceWithOptions(key, 11*time.Second, baseURL)
	}
	expected, err := url.Parse(baseURL)
	if err != nil {
		panic(err)
	}
	fixture := &bulkFixture{status: http.StatusAccepted, body: &bulkBody{Reader: strings.NewReader(response)}, headers: http.Header{}}
	service.Client.Client.Transport = bulkTransport(func(request *http.Request) (*http.Response, error) {
		fixture.calls++
		if fixture.calls != 1 || request.Method != http.MethodPost || request.URL.Scheme != expected.Scheme ||
			request.URL.Host != expected.Host || request.URL.EscapedPath() != expected.EscapedPath()+"/api/v5.0/vehicles/bulk/update" ||
			!reflect.DeepEqual(request.URL.Query(), url.Values{"api_key": {key}, "format": {"json"}}) ||
			request.Body == nil || request.Header.Get("Content-Type") != "application/json" {
			return nil, errors.New("unexpected vehicle bulk update request")
		}
		defer request.Body.Close()
		var got, want interface{}
		decoder := json.NewDecoder(request.Body)
		decoder.UseNumber()
		if err := decoder.Decode(&got); err != nil {
			return nil, err
		}
		if err := decoder.Decode(new(interface{})); err != io.EOF {
			return nil, errors.New("unexpected trailing bulk update body")
		}
		decoder = json.NewDecoder(strings.NewReader(expectedBody))
		decoder.UseNumber()
		if err := decoder.Decode(&want); err != nil {
			return nil, err
		}
		if !reflect.DeepEqual(got, want) {
			return nil, errors.New("unexpected bulk update fields")
		}
		if fixture.failure != nil {
			return nil, fixture.failure
		}
		return &http.Response{StatusCode: fixture.status, Header: fixture.headers, Body: fixture.body}, nil
	})
	return service, fixture
}

func TestV5VehiclesBulkUpdateRequests(t *testing.T) {
	empty, zero, year, maximum := "", int64(0), 0, int64(9223372036854775807)
	input := []vehicles.BulkVehicleUpdate{
		{ID: "van/1 ?#%+&", Alias: &empty, VIN: &empty, RegStateID: &zero, RegCountryID: &maximum, LicensePlate: &empty,
			TypeID: json.RawMessage(`0`), Make: &empty, ModelYear: &year, Model: &empty, YearAcquired: &year, FuelType: &empty, ProfileID: &empty},
		{ID: "車", TypeID: json.RawMessage(`"van"`)},
		{ID: "van/1 ?#%+&"},
	}
	const expected = `{"vehicles":[{"vehicle_id":"van/1 ?#%+&","vehicle_alias":"","vehicle_vin":"","vehicle_reg_state_id":0,"vehicle_reg_country_id":9223372036854775807,"vehicle_license_plate":"","vehicle_type_id":0,"vehicle_make":"","vehicle_model_year":0,"vehicle_model":"","vehicle_year_acquired":0,"fuel_type":"","vehicle_profile_id":""},{"vehicle_id":"車","vehicle_type_id":"van"},{"vehicle_id":"van/1 ?#%+&"}]}`
	for _, baseURL := range []string{"", "https://example.invalid/custom/modules"} {
		service, fixture := newBulkUpdateFixture(baseURL, expected, `{}`)
		client, transport := service.Client.Client, service.Client.Client.Transport
		before, err := json.Marshal(input)
		if err != nil {
			t.Fatal(err)
		}
		result, err := service.BulkUpdate(input)
		if err != nil || result == nil || result.StatusCode != http.StatusAccepted || string(result.Body) != `{}` || fixture.calls != 1 || !fixture.body.closed {
			t.Fatalf("bulk update failed: %v", err)
		}
		after, err := json.Marshal(input)
		if err != nil || string(before) != string(after) || string(input[0].TypeID) != `0` || string(input[1].TypeID) != `"van"` {
			t.Fatal("caller data changed")
		}
		wantTimeout := 11 * time.Second
		if baseURL == "" {
			wantTimeout = route4me.DefaultTimeout
		}
		if service.Client.Client != client || reflect.ValueOf(client.Transport).Pointer() != reflect.ValueOf(transport).Pointer() || client.Timeout != wantTimeout {
			t.Fatal("configured client, transport or timeout changed")
		}
	}
}

func TestV5VehiclesBulkUpdateTypeValues(t *testing.T) {
	for _, value := range []string{`0`, `-1`, `9007199254740993123456789`, `"van"`, `""`, `"0007"`, `"7"`, ` "van" `} {
		service, fixture := newBulkUpdateFixture("https://example.invalid", `{"vehicles":[{"vehicle_id":"van-1","vehicle_type_id":`+value+`}]}`, `{}`)
		input := []vehicles.BulkVehicleUpdate{{ID: "van-1", TypeID: json.RawMessage(value)}}
		if result, err := service.BulkUpdate(input); err != nil || result == nil || fixture.calls != 1 || !fixture.body.closed || string(input[0].TypeID) != value {
			t.Fatalf("type representation %q failed: %v", value, err)
		}
	}
	for _, value := range []string{`null`, `true`, `[]`, `{}`, `1.5`, `1e2`, `{`, `1 2`, ` `} {
		service, fixture := newBulkUpdateFixture("https://example.invalid", `{}`, `{}`)
		if result, err := service.BulkUpdate([]vehicles.BulkVehicleUpdate{{ID: "van-1", TypeID: json.RawMessage(value)}}); err == nil || result != nil || fixture.calls != 0 {
			t.Fatalf("invalid type %q sent a request", value)
		}
	}
}

func TestV5VehiclesBulkUpdateValidation(t *testing.T) {
	for _, input := range [][]vehicles.BulkVehicleUpdate{nil, {}, {{ID: ""}}, {{ID: "valid"}, {ID: ""}}} {
		service, fixture := newBulkUpdateFixture("https://example.invalid", `{}`, `{}`)
		if result, err := service.BulkUpdate(input); err == nil || result != nil || fixture.calls != 0 {
			t.Fatal("invalid selection or record sent a request")
		}
	}
}

func TestV5VehiclesBulkUpdateResponse(t *testing.T) {
	const response = " \n" + `{"accepted":true,"job_id":"example-job","unknown":{"count":9007199254740993,"decimal":1.2300,"value":null}}` + "\t "
	service, fixture := newBulkUpdateFixture("https://example.invalid", `{"vehicles":[{"vehicle_id":"van-1"}]}`, response)
	fixture.headers.Set("X-Job-Id", "example-job")
	fixture.headers.Set("Location", "https://other.invalid/jobs/example-job")
	fixture.headers["X-Extra"] = []string{"first", "second"}
	result, err := service.BulkUpdate([]vehicles.BulkVehicleUpdate{{ID: "van-1"}})
	if err != nil || result == nil || result.StatusCode != http.StatusAccepted || string(result.Body) != response || fixture.calls != 1 || !fixture.body.closed || !reflect.DeepEqual(result.Headers, fixture.headers) {
		t.Fatalf("bulk update acknowledgment failed: %v", err)
	}
	result.Headers["X-Extra"][0] = "changed"
	if fixture.headers.Get("X-Extra") != "first" || cap(result.Body) != len(result.Body) {
		t.Fatal("header ownership or body capacity changed")
	}
}

func TestV5VehiclesBulkUpdateErrors(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		status     int
		readError  bool
	}{
		{"syntax", `{`, 202, false},
		{"trailing", `{} {}`, 202, false},
		{"null", `null`, 202, false},
		{"array", `[]`, 202, false},
		{"scalar", `1`, 202, false},
		{"OK", `{}`, 200, false},
		{"no content", "", 204, false},
		{"invalid", `{"error":"synthetic"}`, 406, false},
		{"server", "unavailable", 503, false},
		{"read", `{}`, 202, true},
		{"error read", `{}`, 406, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service, fixture := newBulkUpdateFixture("https://example.invalid", `{"vehicles":[{"vehicle_id":"van-1"}]}`, tc.body)
			fixture.status = tc.status
			if tc.readError {
				fixture.body.Reader = io.MultiReader(fixture.body.Reader, bulkReadError{})
			}
			result, err := service.BulkUpdate([]vehicles.BulkVehicleUpdate{{ID: "van-1"}})
			if err == nil || result != nil || fixture.calls != 1 || !fixture.body.closed {
				t.Fatal("expected one failed request without a partial result")
			}
			if tc.readError {
				if !errors.Is(err, io.ErrUnexpectedEOF) {
					t.Fatal("read error lost")
				}
			} else if tc.status != http.StatusAccepted {
				var httpError *vehicles.HTTPError
				if !errors.As(err, &httpError) || httpError.StatusCode != tc.status || string(httpError.Body) != tc.body || !errors.Is(err, route4me.InvalidStatusCode) {
					t.Fatal("HTTP error status or body lost")
				}
			}
		})
	}
	service, fixture := newBulkUpdateFixture("https://example.invalid", `{"vehicles":[{"vehicle_id":"van-1"}]}`, `{}`)
	failure := errors.New("synthetic transport failure")
	fixture.failure = failure
	if result, err := service.BulkUpdate([]vehicles.BulkVehicleUpdate{{ID: "van-1"}}); result != nil || !errors.Is(err, failure) || fixture.calls != 1 {
		t.Fatal("transport error or request count changed")
	}
}

func ExampleV5Service_BulkUpdate() {
	// Install the in-memory transport before any request. For account requests,
	// use vehicles.NewV5Service with the account API key.
	service, _ := newBulkUpdateFixture("https://example.invalid", `{"vehicles":[{"vehicle_id":"van-1","vehicle_alias":"Delivery van","vehicle_type_id":"van"}]}`, `{}`)
	alias := "Delivery van"
	response, err := service.BulkUpdate([]vehicles.BulkVehicleUpdate{
		{ID: "van-1", Alias: &alias, TypeID: json.RawMessage(`"van"`)},
	})
	if err != nil {
		fmt.Println("Bulk update failed:", err)
		return
	}
	// HTTP 202 is an acknowledgment, not proof of completed updates.
	fmt.Println("Accepted:", response.StatusCode)
	// Output: Accepted: 202
}
