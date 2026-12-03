package vehicleprofiles_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"time"

	"github.com/route4me/route4me-go-sdk/vehicleprofiles"
)

// profileExampleServer supplies synthetic responses without provider calls.
func profileExampleServer(method, path, body, response string) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		query := url.Values{"api_key": {"example-key"}, "format": {"json"}}
		if request.Method != method || request.URL.Path != path || !reflect.DeepEqual(request.URL.Query(), query) {
			http.Error(w, "unexpected example request", http.StatusBadRequest)
			return
		}
		if body != "" {
			var got, want interface{}
			if json.NewDecoder(request.Body).Decode(&got) != nil ||
				json.Unmarshal([]byte(body), &want) != nil || !reflect.DeepEqual(got, want) {
				http.Error(w, "unexpected example body", http.StatusBadRequest)
				return
			}
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, response)
	}))
}

func ExampleService_List() {
	server := profileExampleServer(http.MethodGet, "/api/v5.0/vehicle-profiles", "",
		`[{"vehicle_profile_id":17},{"vehicle_profile_id":23}]`)
	defer server.Close()
	service := vehicleprofiles.NewServiceWithOptions("example-key", time.Second, server.URL)

	profiles, err := service.List(nil)
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, profile := range profiles.Data {
		fmt.Println(profile.ID)
	}
	// Output:
	// 17
	// 23
}

func ExampleService_Get() {
	server := profileExampleServer(http.MethodGet, "/api/v5.0/vehicle-profiles/17", "",
		`{"vehicle_profile_id":"17"}`)
	defer server.Close()
	service := vehicleprofiles.NewServiceWithOptions("example-key", time.Second, server.URL)

	profile, err := service.Get(17)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Printf("Profile %s\n", profile.ID)
	// Output: Profile 17
}

func ExampleService_Create() {
	server := profileExampleServer(http.MethodPost, "/api/v5.0/vehicle-profiles",
		`{"name":"Delivery van","root_member_id":42}`, `{"vehicle_profile_id":17}`)
	defer server.Close()
	service := vehicleprofiles.NewServiceWithOptions("example-key", time.Second, server.URL)

	name, memberID := "Delivery van", int64(42)
	profile, err := service.Create(&vehicleprofiles.Profile{Name: &name, RootMemberID: &memberID})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Printf("Created profile %s\n", profile.ID)
	// Output: Created profile 17
}

func ExampleService_Update() {
	server := profileExampleServer(http.MethodPatch, "/api/v5.0/vehicle-profiles/17",
		`{"is_default":false}`, `{"vehicle_profile_id":17,"is_default":false}`)
	defer server.Close()
	service := vehicleprofiles.NewServiceWithOptions("example-key", time.Second, server.URL)

	// A non-nil pointer explicitly sends false; nil leaves the field unchanged.
	isDefault := false
	profile, err := service.Update(17, &vehicleprofiles.Profile{IsDefault: &isDefault})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Printf("Updated profile %s\n", profile.ID)
	// Output: Updated profile 17
}

func ExampleService_Delete() {
	server := profileExampleServer(http.MethodDelete, "/api/v5.0/vehicle-profiles/17",
		`{}`, `{"vehicle_profile_id":17}`)
	defer server.Close()
	service := vehicleprofiles.NewServiceWithOptions("example-key", time.Second, server.URL)

	profile, err := service.Delete(17)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Printf("Deleted profile %s\n", profile.ID)
	// Output: Deleted profile 17
}
