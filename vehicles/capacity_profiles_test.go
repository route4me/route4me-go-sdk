package vehicles_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/vehicles"
)

func capacityProfileFixture(path, body, response string) (*vehicles.V5Service, *v5VehicleFixture) {
	service, fixture := newV5VehicleFixture(http.MethodPatch, "", nil, body, response)
	fixture.path = "/modules/api/v5.0/vehicle-capacity-profiles/" + path
	return service, fixture
}

func ExampleV5Service_UpdateCapacityProfile() {
	// Update the capacity profile resource, whose ID belongs in the URL path.
	// This fixture validates the request entirely in memory without an account.
	service, _ := capacityProfileFixture("17", `{"max_volume":25,"max_weight":1000,"max_items_number":90}`,
		`{"data":{"vehicle_capacity_profile_id":17,"name":"Delivery van capacity","max_volume":25,"max_weight":1000,"max_items_number":90,"max_volume_unit":"cu m","max_weight_unit":"kg"}}`)
	volume, weight, items := 25.0, 1000.0, int64(90)
	profile, err := service.UpdateCapacityProfile(17, &vehicles.CapacityProfileParams{
		MaxVolume: &volume, MaxWeight: &weight, MaxItemsNumber: &items,
	})
	if err != nil {
		fmt.Println("Update capacity profile failed:", err)
		return
	}
	if profile.MaxItemsNumber == nil {
		fmt.Println("Response did not include an item limit")
		return
	}
	fmt.Printf("Profile %s item limit: %d\n", profile.ID, *profile.MaxItemsNumber)
	// Output: Profile 17 item limit: 90
}

func TestV5CapacityProfileRequest(t *testing.T) {
	empty, zero, items := "", 0.0, int64(0)
	rootMemberID, profileID := int64(9007199254740993), int64(9223372036854775807)
	volumeUnit, weightUnit := "cu m", "kg"
	input := &vehicles.CapacityProfileParams{
		RootMemberID: &rootMemberID, Name: &empty, MaxVolume: &zero, MaxWeight: &zero,
		MaxItemsNumber: &items, MaxRevenue: &zero, MaxVolumeUnit: &volumeUnit, MaxWeightUnit: &weightUnit,
	}
	before, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	service, fixture := capacityProfileFixture("9223372036854775807",
		`{"root_member_id":9007199254740993,"name":"","max_volume":0,"max_weight":0,"max_items_number":0,"max_revenue":0,"max_volume_unit":"cu m","max_weight_unit":"kg"}`,
		`{"data":{"vehicle_capacity_profile_id":"9223372036854775807","root_member_id":9007199254740993,"name":"","max_volume":0,"max_weight":0,"max_items_number":0,"max_revenue":0,"created_at":"2026-01-01T00:00:00Z","updated_at":"2026-01-02T00:00:00Z","deleted_at":null,"max_volume_unit":"cu m","max_weight_unit":"kg"}}`)
	client := service.Client.Client
	client.Timeout = 37 * time.Second
	profile, err := service.UpdateCapacityProfile(profileID, input)
	if err != nil || profile == nil || fixture.calls != 1 {
		t.Fatalf("UpdateCapacityProfile = %v, %v; calls = %d", profile, err, fixture.calls)
	}
	if profile.ID.String() != "9223372036854775807" || !reflect.DeepEqual(profile.CapacityProfileParams, *input) || profile.CreatedAt == nil || profile.UpdatedAt == nil || profile.DeletedAt != nil {
		t.Fatalf("unexpected profile fields: %+v", profile)
	}
	after, err := json.Marshal(input)
	if err != nil || string(before) != string(after) || rootMemberID != 9007199254740993 || profileID != 9223372036854775807 {
		t.Fatal("input fields were mutated")
	}
	if service.Client.Client != client || client.Transport != fixture || client.Timeout != 37*time.Second {
		t.Fatal("configured client, transport or timeout changed")
	}
}

func TestV5CapacityProfileResponseShapes(t *testing.T) {
	for _, tc := range []struct {
		name, response, volumeUnit, weightUnit string
	}{
		{"wrapped", `{"data":{"vehicle_capacity_profile_id":17,"max_volume_unit":"cu m","max_weight_unit":"kg"}}`, "cu m", "kg"},
		{"bare plural", `{"vehicle_capacity_profile_id":17,"max_volume_units":"cu ft","max_weight_units":"lb"}`, "cu ft", "lb"},
		{"wrapped plural", `{"data":{"vehicle_capacity_profile_id":17,"max_volume_units":"cu ft","max_weight_units":"lb"}}`, "cu ft", "lb"},
		{"null units", `{"vehicle_capacity_profile_id":17,"max_volume_unit":null,"max_volume_units":"cu ft","max_weight_unit":null,"max_weight_units":"lb"}`, "cu ft", "lb"},
		{"canonical precedence", `{"vehicle_capacity_profile_id":17,"max_volume_unit":"","max_volume_units":"cu ft","max_weight_unit":"kg","max_weight_units":"lb"}`, "", "kg"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service, fixture := capacityProfileFixture("17", `{}`, tc.response)
			profile, err := service.UpdateCapacityProfile(17, &vehicles.CapacityProfileParams{})
			if err != nil || profile == nil || profile.ID.String() != "17" || profile.MaxVolumeUnit == nil || *profile.MaxVolumeUnit != tc.volumeUnit || profile.MaxWeightUnit == nil || *profile.MaxWeightUnit != tc.weightUnit || fixture.calls != 1 {
				t.Fatalf("profile = %v, error = %v", profile, err)
			}
		})
	}
}

func TestV5CapacityProfileInvalidInput(t *testing.T) {
	service, fixture := capacityProfileFixture("17", `{}`, `{"data":{"vehicle_capacity_profile_id":17}}`)
	for _, id := range []int64{0, -1} {
		if profile, err := service.UpdateCapacityProfile(id, &vehicles.CapacityProfileParams{}); err == nil || profile != nil {
			t.Errorf("accepted invalid profile ID %d", id)
		}
	}
	if profile, err := service.UpdateCapacityProfile(17, nil); err == nil || profile != nil {
		t.Error("accepted nil input")
	}
	if fixture.calls != 0 {
		t.Fatal("invalid input sent a request")
	}
}

func TestV5CapacityProfileErrors(t *testing.T) {
	transportError := errors.New("synthetic capacity profile failure")
	for _, tc := range []struct {
		name        string
		status      int
		body        string
		readFailure bool
	}{
		{"transport", 0, "", false},
		{"HTTP", http.StatusBadRequest, `{"error":"synthetic rejection"}`, false},
		{"created status", http.StatusCreated, `{"data":{"vehicle_capacity_profile_id":17}}`, false},
		{"no content", http.StatusNoContent, "", false},
		{"JSON", http.StatusOK, `{`, false},
		{"missing profile", http.StatusOK, `{}`, false},
		{"null profile", http.StatusOK, `{"data":null}`, false},
		{"wrong profile", http.StatusOK, `{"data":[]}`, false},
		{"invalid ID", http.StatusOK, `{"data":{"vehicle_capacity_profile_id":"not-a-number"}}`, false},
		{"read", http.StatusOK, "", true},
		{"HTTP read", http.StatusBadGateway, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service, fixture := capacityProfileFixture("17", `{}`, tc.body)
			fixture.status = tc.status
			body := &v5VehicleObservedBody{reader: strings.NewReader(tc.body)}
			fixture.responseBody = body
			if tc.readFailure {
				body.reader = v5VehicleReadFailure{}
			}
			if tc.name == "transport" {
				fixture.transportErr = transportError
			}
			profile, err := service.UpdateCapacityProfile(17, &vehicles.CapacityProfileParams{})
			if err == nil || profile != nil || fixture.calls != 1 {
				t.Fatalf("unexpected result: %v, %v", profile, err)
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
			case tc.name == "JSON":
				var syntaxError *json.SyntaxError
				if !errors.As(err, &syntaxError) {
					t.Fatalf("JSON error lost: %v", err)
				}
			}
		})
	}
}
