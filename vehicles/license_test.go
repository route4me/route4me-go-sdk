package vehicles_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/vehicles"
)

func ExampleV5Service_GetProfileByLicense() {
	// Use vehicles.NewV5Service(apiKey) for account requests. This example
	// replaces its transport with a strict in-memory fixture.
	service, _ := newV5VehicleFixture(http.MethodGet, "/license",
		url.Values{"vehicle_license_plate": []string{"EXAMPLE-1"}}, "",
		`{"vehicle_id":"van-1","vehicle_license_plate":"EXAMPLE-1","profile":{"name":"Delivery van","vehicle_profile_code":"van"}}`)
	vehicle, err := service.GetProfileByLicense("EXAMPLE-1")
	if err != nil {
		fmt.Println("License lookup failed:", err)
		return
	}
	if vehicle == nil || vehicle.Profile == nil || vehicle.Profile.Name == nil {
		fmt.Println("No vehicle profile returned")
		return
	}
	fmt.Printf("%s: %s\n", vehicle.ID, *vehicle.Profile.Name)
	// Output: van-1: Delivery van
}

func TestV5VehiclesLicenseRequest(t *testing.T) {
	for _, plate := range []string{"EXAMPLE-1", " A+B &/?#=é "} {
		service, fixture := newV5VehicleFixture(http.MethodGet, "/license",
			url.Values{"vehicle_license_plate": []string{plate}}, "", `{"vehicle_id":"van-1"}`)
		client := service.Client.Client
		client.Timeout = 37 * time.Second
		vehicle, err := service.GetProfileByLicense(plate)
		if err != nil || vehicle == nil || vehicle.ID != "van-1" || fixture.calls != 1 {
			t.Fatalf("license lookup = %+v, %v; calls = %d", vehicle, err, fixture.calls)
		}
		if service.Client.Client != client || client.Transport != fixture || client.Timeout != 37*time.Second {
			t.Fatal("configured client, transport or timeout changed")
		}
	}
	service, fixture := newV5VehicleFixture(http.MethodGet, "/license", nil, "", "")
	if vehicle, err := service.GetProfileByLicense(""); err == nil || vehicle != nil || fixture.calls != 0 {
		t.Fatal("empty plate was accepted or sent a request")
	}
}

func TestV5VehiclesLicenseResponse(t *testing.T) {
	response := `{"vehicle_id":"van-1","vehicle_alias":"Delivery van","vehicle_vin":"SYNTHETIC-VIN","vehicle_license_plate":"EXAMPLE-1","vehicle_make":"Example","vehicle_model_year":2026,"vehicle_model":"Van","vehicle_year_acquired":2025,"vehicle_cost_new":0,"purchased_new":false,"license_start_date":"2026-01-01T00:00:00Z","license_end_date":"","is_operational":false,"profile":{"name":"Standard van","height":2.5,"width":2,"length":5.5,"weight":3500,"max_weight_per_axle":2000,"fuel_type":"electric","fuel_consumption_city":0,"fuel_consumption_highway":12.5,"hazmat_type":"general","vehicle_profile_code":"van"}}`
	service, fixture := newV5VehicleFixture(http.MethodGet, "/license",
		url.Values{"vehicle_license_plate": []string{"EXAMPLE-1"}}, "", response)
	body := &v5VehicleObservedBody{reader: strings.NewReader(response)}
	fixture.responseBody = body
	vehicle, err := service.GetProfileByLicense("EXAMPLE-1")
	if err != nil || vehicle == nil || fixture.calls != 1 || !body.closed {
		t.Fatalf("license response = %+v, %v; calls = %d; closed = %v", vehicle, err, fixture.calls, body.closed)
	}
	if vehicle.ID != "van-1" || vehicle.Alias == nil || *vehicle.Alias != "Delivery van" ||
		vehicle.VIN == nil || *vehicle.VIN != "SYNTHETIC-VIN" || vehicle.LicensePlate == nil || *vehicle.LicensePlate != "EXAMPLE-1" ||
		vehicle.Make == nil || *vehicle.Make != "Example" || vehicle.ModelYear == nil || *vehicle.ModelYear != 2026 ||
		vehicle.Model == nil || *vehicle.Model != "Van" || vehicle.YearAcquired == nil || *vehicle.YearAcquired != 2025 ||
		vehicle.CostNew == nil || *vehicle.CostNew != 0 || vehicle.PurchasedNew == nil || *vehicle.PurchasedNew ||
		vehicle.LicenseStartDate == nil || *vehicle.LicenseStartDate != "2026-01-01T00:00:00Z" ||
		vehicle.LicenseEndDate == nil || *vehicle.LicenseEndDate != "" || vehicle.IsOperational == nil || *vehicle.IsOperational {
		t.Fatal("vehicle fields or explicit zero values were lost")
	}
	profile := vehicle.Profile
	if profile == nil || profile.Name == nil || *profile.Name != "Standard van" ||
		profile.Height == nil || *profile.Height != 2.5 || profile.Width == nil || *profile.Width != 2 ||
		profile.Length == nil || *profile.Length != 5.5 || profile.Weight == nil || *profile.Weight != 3500 ||
		profile.MaxWeightPerAxle == nil || *profile.MaxWeightPerAxle != 2000 || profile.FuelType == nil || *profile.FuelType != "electric" ||
		profile.FuelConsumptionCity == nil || *profile.FuelConsumptionCity != 0 ||
		profile.FuelConsumptionHighway == nil || *profile.FuelConsumptionHighway != 12.5 ||
		profile.HazmatType == nil || *profile.HazmatType != "general" || profile.Code == nil || *profile.Code != "van" {
		t.Fatal("nested profile fields or explicit zero values were lost")
	}
	for _, response := range []string{`{"vehicle_id":"van-1"}`, `{"vehicle_id":"van-1","profile":null}`} {
		service, _ = newV5VehicleFixture(http.MethodGet, "/license",
			url.Values{"vehicle_license_plate": []string{"EXAMPLE-1"}}, "", response)
		vehicle, err = service.GetProfileByLicense("EXAMPLE-1")
		if err != nil || vehicle == nil || vehicle.ID != "van-1" || vehicle.Profile != nil || vehicle.CostNew != nil {
			t.Fatalf("absent profile = %+v, %v", vehicle, err)
		}
	}
	service, _ = newV5VehicleFixture(http.MethodGet, "/license",
		url.Values{"vehicle_license_plate": []string{"EXAMPLE-1"}}, "", `null`)
	if vehicle, err = service.GetProfileByLicense("EXAMPLE-1"); err != nil || vehicle != nil {
		t.Fatalf("null response = %+v, %v", vehicle, err)
	}
}

func TestV5VehiclesLicenseErrors(t *testing.T) {
	transportError := errors.New("synthetic license lookup failure")
	for _, tc := range []struct {
		name        string
		status      int
		body        string
		readFailure bool
	}{
		{"transport", 0, "", false},
		{"not found", http.StatusNotFound, `{"error":"synthetic missing plate"}`, false},
		{"HTML", http.StatusBadGateway, `<html>synthetic failure</html>`, false},
		{"created status", http.StatusCreated, `{"vehicle_id":"van-1"}`, false},
		{"no content", http.StatusNoContent, "", false},
		{"JSON", http.StatusOK, `{`, false},
		{"trailing JSON", http.StatusOK, `{"vehicle_id":"van-1"} {}`, false},
		{"wrong response", http.StatusOK, `[]`, false},
		{"wrong profile", http.StatusOK, `{"profile":[]}`, false},
		{"invalid number", http.StatusOK, `{"profile":{"height":"invalid"}}`, false},
		{"partial vehicle", http.StatusOK, `{"vehicle_id":"van-1","purchased_new":"invalid"}`, false},
		{"read", http.StatusOK, "", true},
		{"HTTP read", http.StatusBadGateway, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service, fixture := newV5VehicleFixture(http.MethodGet, "/license",
				url.Values{"vehicle_license_plate": []string{"EXAMPLE-1"}}, "", tc.body)
			fixture.status = tc.status
			body := &v5VehicleObservedBody{reader: strings.NewReader(tc.body)}
			fixture.responseBody = body
			if tc.readFailure {
				body.reader = v5VehicleReadFailure{}
			}
			if tc.name == "transport" {
				fixture.transportErr = transportError
			}
			vehicle, err := service.GetProfileByLicense("EXAMPLE-1")
			if err == nil || vehicle != nil || fixture.calls != 1 {
				t.Fatalf("license error result = %v, %v; calls = %d", vehicle, err, fixture.calls)
			}
			if tc.name != "transport" && !body.closed {
				t.Fatal("response body was not closed")
			}
			switch {
			case tc.name == "transport":
				if !errors.Is(err, transportError) {
					t.Fatalf("transport error lost: %v", err)
				}
			case tc.readFailure:
				if !errors.Is(err, io.ErrUnexpectedEOF) {
					t.Fatalf("read error lost: %v", err)
				}
			case tc.status != http.StatusOK:
				var statusError *vehicles.HTTPError
				if !errors.Is(err, route4me.InvalidStatusCode) || !errors.As(err, &statusError) || statusError.StatusCode != tc.status || string(statusError.Body) != tc.body {
					t.Fatalf("HTTP status/body lost: %v", err)
				}
			case tc.name == "JSON" || tc.name == "trailing JSON":
				var syntaxError *json.SyntaxError
				if !errors.As(err, &syntaxError) {
					t.Fatalf("JSON error lost: %v", err)
				}
			}
		})
	}
}
