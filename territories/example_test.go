package territories_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/territories"
)

type exampleTransport func(*http.Request) (*http.Response, error)

func (transport exampleTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return transport(r)
}

// The examples use an in-memory transport. An application supplies its own
// API key and HTTP client when initializing territories.Service.
func territoryExample(method, id, name, response string) *territories.Service {
	return areaExample("/api.v4/territory.php", method, id, name, response)
}

func areaExample(path, method, id, name, response string) *territories.Service {
	client := route4me.NewClientWithOptions("example-key", route4me.DefaultTimeout, "https://example.invalid")
	client.Client.Transport = exampleTransport(func(r *http.Request) (*http.Response, error) {
		if r.Body != nil {
			defer r.Body.Close()
		}
		query := url.Values{"api_key": {"example-key"}, "format": {"json"}}
		if id != "" {
			query.Set("territory_id", id)
		}
		if r.Method != method || r.URL.Path != path || !reflect.DeepEqual(r.URL.Query(), query) {
			return nil, fmt.Errorf("unexpected territory request")
		}
		if method == http.MethodPost || method == http.MethodPut {
			var body struct {
				ID    string `json:"territory_id"`
				Name  string `json:"territory_name"`
				Color string `json:"territory_color"`
				Shape struct {
					Type string   `json:"type"`
					Data []string `json:"data"`
				} `json:"territory"`
			}
			if r.Body == nil || r.Header.Get("Content-Type") != "application/json" {
				return nil, fmt.Errorf("expected territory JSON")
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				return nil, err
			}
			if body.ID != id || body.Name != name || body.Color != "336699" || body.Shape.Type != "circle" ||
				!reflect.DeepEqual(body.Shape.Data, []string{"38.25,-121.5", "5000"}) {
				return nil, fmt.Errorf("unexpected territory definition")
			}
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(response))}, nil
	})
	return &territories.Service{Client: client}
}

func ExampleService_AddTerritory() {
	service := territoryExample(http.MethodPost, "", "North",
		`{"territory_id":"area-1","territory_name":"North"}`)
	area, err := service.AddTerritory(&territories.Territory{
		Name: "North", Color: "336699",
		Territory: territories.TerritoryShape{Type: territories.Circle, Data: []string{"38.25,-121.5", "5000"}},
	})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(area.ID, area.Name)
	// Output: area-1 North
}

func ExampleService_GetTerritory() {
	service := territoryExample(http.MethodGet, "area-1", "",
		`{"territory_id":"area-1","territory_name":"North","territory":{"type":"circle","data":["38.25,-121.5","5000"]}}`)
	area, err := service.GetTerritory(&territories.Query{ID: "area-1"})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(area.Name, area.Territory.Type)
	// Output: North circle
}

func ExampleService_GetTerritories() {
	service := territoryExample(http.MethodGet, "", "",
		`[{"territory_id":"area-1","territory_name":"North"},{"territory_id":"area-2","territory_name":"South"}]`)
	areas, err := service.GetTerritories(&territories.Query{})
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, area := range areas {
		fmt.Println(area.ID, area.Name)
	}
	// Output:
	// area-1 North
	// area-2 South
}

func ExampleService_UpdateTerritory() {
	service := territoryExample(http.MethodPut, "area-1", "North depot",
		`{"territory_id":"area-1","territory_name":"North depot"}`)
	area, err := service.UpdateTerritory(&territories.Territory{
		ID: "area-1", Name: "North depot", Color: "336699",
		Territory: territories.TerritoryShape{Type: territories.Circle, Data: []string{"38.25,-121.5", "5000"}},
	})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(area.ID, area.Name)
	// Output: area-1 North depot
}

func ExampleService_DeleteTerritory() {
	service := territoryExample(http.MethodDelete, "area-1", "", `{"status":true}`)
	if err := service.DeleteTerritory(&territories.Query{ID: "area-1"}); err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("Deleted area-1")
	// Output: Deleted area-1
}
