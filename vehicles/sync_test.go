package vehicles_test

import (
	"errors"
	"net/http"
	"testing"

	"github.com/route4me/route4me-go-sdk/vehicles"
)

func TestV5VehiclesSyncPending(t *testing.T) {
	const gatewayID int64 = 9007199254740993
	empty, sedan, diesel, year, zero := "", "sedan", "diesel", 2024, int64(0)
	minimal := vehicles.PendingVehicle{Alias: "van", GatewayConnectionID: gatewayID, GatewayVehicleID: 42}
	full := minimal
	full.VIN, full.LicensePlate, full.TypeID = &empty, &empty, &sedan
	full.RegStateID, full.RegCountryID, full.ExternalTelematicsVehicleID = &zero, &zero, &gatewayID
	full.Make, full.Model, full.ModelYear, full.YearAcquired, full.FuelType = &empty, &empty, &year, &year, &diesel
	for _, test := range []struct {
		input vehicles.PendingVehicle
		body  string
	}{
		{minimal, `{"vehicle_alias":"van","r4m_telematics_gateway_connection_id":9007199254740993,"r4m_telematics_gateway_vehicle_id":42}`},
		{full, `{"vehicle_alias":"van","r4m_telematics_gateway_connection_id":9007199254740993,"r4m_telematics_gateway_vehicle_id":42,"vehicle_vin":"","vehicle_license_plate":"","vehicle_type_id":"sedan","vehicle_reg_state_id":0,"vehicle_reg_country_id":0,"external_telematics_vehicle_id":9007199254740993,"vehicle_make":"","vehicle_model":"","vehicle_model_year":2024,"vehicle_year_acquired":2024,"fuel_type":"diesel"}`},
	} {
		service, fixture := newV5VehicleFixture(http.MethodPost, "/sync/pending", nil, test.body, `{"vehicle_id":"van-1","vehicle_type_id":17,"external_telematics_vehicle_id":9007199254740993}`)
		input := test.input
		got, err := service.SyncPending(&input)
		if err != nil || got == nil || got.ID != "van-1" || got.TypeID == nil || *got.TypeID != 17 || got.ExternalTelematicsVehicleID == nil || *got.ExternalTelematicsVehicleID != gatewayID || fixture.calls != 1 || input != test.input {
			t.Fatalf("sync returned %v, error %v, calls %d", got, err, fixture.calls)
		}
	}
}

func TestV5VehiclesSyncPendingErrors(t *testing.T) {
	const want = `{"vehicle_alias":"van","r4m_telematics_gateway_connection_id":0,"r4m_telematics_gateway_vehicle_id":0}`
	service, fixture := newV5VehicleFixture(http.MethodPost, "/sync/pending", nil, want, "pending vehicle rejected")
	for _, input := range []*vehicles.PendingVehicle{nil, {}} {
		if got, err := service.SyncPending(input); err == nil || got != nil || fixture.calls != 0 {
			t.Fatal("missing vehicle or alias was accepted")
		}
	}
	fixture.status = http.StatusNotAcceptable
	got, err := service.SyncPending(&vehicles.PendingVehicle{Alias: "van"})
	var httpErr *vehicles.HTTPError
	if got != nil || !errors.As(err, &httpErr) || httpErr.StatusCode != http.StatusNotAcceptable || string(httpErr.Body) != "pending vehicle rejected" || fixture.calls != 1 {
		t.Fatalf("sync rejection returned %v, error %v, calls %d", got, err, fixture.calls)
	}
}
