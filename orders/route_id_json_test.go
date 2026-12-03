package orders

import (
	"encoding/json"
	"testing"

	"github.com/route4me/route4me-go-sdk/utils"
)

func TestOrderRouteIDJSON(t *testing.T) {
	var order Order
	if err := json.Unmarshal([]byte(`{"order_id":123,"route_id":"route-456"}`), &order); err != nil {
		t.Fatal(err)
	}
	if order.ID != 123 || order.RouteID != "route-456" {
		t.Fatalf("decoded order = %+v", order)
	}

	for _, routeID := range []string{"route-456", ""} {
		order.RouteID = routeID
		data, err := json.Marshal(order)
		if err != nil {
			t.Fatal(err)
		}
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(data, &fields); err != nil {
			t.Fatal(err)
		}
		if _, present := fields["RouteID"]; present {
			t.Fatalf("Go field name leaked into JSON: %s", data)
		}
		value, present := fields["route_id"]
		if routeID == "" {
			if present {
				t.Fatalf("empty route_id was not omitted: %s", data)
			}
		} else if string(value) != `"route-456"` {
			t.Fatalf("route_id = %s", value)
		}
		if got := utils.StructToURLValues("http", &order).Get("route_id"); got != routeID {
			t.Fatalf("existing query route_id = %q, want %q", got, routeID)
		}
	}
}
