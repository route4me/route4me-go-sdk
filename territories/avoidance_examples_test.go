package territories_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/route4me/route4me-go-sdk/territories"
)

const avoidancePath = "/api.v4/avoidance.php"

func ExampleService_AddAvoidanceZone() {
	service := areaExample(avoidancePath, http.MethodPost, "", "Roadworks",
		`{"territory_id":"zone-1","territory_name":"Roadworks"}`)
	zone, err := service.AddAvoidanceZone(&territories.AvoidanceZone{
		Name: "Roadworks", Color: "336699",
		Territory: territories.TerritoryShape{Type: territories.Circle, Data: []string{"38.25,-121.5", "5000"}},
	})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(zone.ID, zone.Name)
	// Output: zone-1 Roadworks
}

func ExampleService_GetAvoidanceZone() {
	service := areaExample(avoidancePath, http.MethodGet, "zone-1", "",
		`{"territory_id":"zone-1","territory_name":"Roadworks","territory":{"type":"circle","data":["38.25,-121.5","5000"]}}`)
	zone, err := service.GetAvoidanceZone(&territories.Query{ID: "zone-1"})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(zone.Name, zone.Territory.Type)
	// Output: Roadworks circle
}

func ExampleService_GetAvoidanceZones() {
	service := areaExample(avoidancePath, http.MethodGet, "", "",
		`[{"territory_id":"zone-1","territory_name":"Roadworks"},{"territory_id":"zone-2","territory_name":"Closed bridge"}]`)
	zones, err := service.GetAvoidanceZones(&territories.Query{})
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, zone := range zones {
		fmt.Println(zone.ID, zone.Name)
	}
	// Output:
	// zone-1 Roadworks
	// zone-2 Closed bridge
}

func ExampleService_UpdateAvoidanceZone() {
	service := areaExample(avoidancePath, http.MethodPut, "zone-1", "Night closure",
		`{"territory_id":"zone-1","territory_name":"Night closure"}`)
	zone, err := service.UpdateAvoidanceZone(&territories.AvoidanceZone{
		ID: "zone-1", Name: "Night closure", Color: "336699",
		Territory: territories.TerritoryShape{Type: territories.Circle, Data: []string{"38.25,-121.5", "5000"}},
	})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(zone.ID, zone.Name)
	// Output: zone-1 Night closure
}

func ExampleService_DeleteAvoidanceZone() {
	service := areaExample(avoidancePath, http.MethodDelete, "zone-1", "", `{"status":true}`)
	if err := service.DeleteAvoidanceZone(&territories.Query{ID: "zone-1"}); err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("Deleted zone-1")
	// Output: Deleted zone-1
}

func TestUpdateAvoidanceZoneNil(t *testing.T) {
	service := &territories.Service{}
	if _, err := service.UpdateAvoidanceZone(nil); err == nil {
		t.Fatal("expected an error for a missing avoidance zone")
	}
}
