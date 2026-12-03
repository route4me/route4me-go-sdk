package users_test

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"testing"

	"github.com/route4me/route4me-go-sdk"
)

const capabilitiesEndpoint = "/api/member/capabilities.php"

func TestUserReadsCapabilities(t *testing.T) {
	service := userReadService(t, capabilitiesEndpoint, url.Values{}, http.StatusOK,
		`{"avoid":["tolls"],"avoid_roads":["highways"],"features":{"sample":true,"other":false},"travelModes":{"D":"Driving"},"navigateBy":["app"],"LicensedModules":["one","two"],"commercial":false}`)
	result, err := service.GetMemberCapabilities()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(result.Avoid, []string{"tolls"}) || !reflect.DeepEqual(result.AvoidRoads, []string{"highways"}) ||
		!reflect.DeepEqual(result.Features, map[string]bool{"sample": true, "other": false}) ||
		!reflect.DeepEqual(result.TravelModes, map[string]string{"D": "Driving"}) ||
		!reflect.DeepEqual(result.NavigateBy, []string{"app"}) || !reflect.DeepEqual(result.LicensedModules, []string{"one", "two"}) ||
		result.Commercial == nil || *result.Commercial {
		t.Error("capability fields were lost")
	}
	service = userReadService(t, capabilitiesEndpoint, url.Values{}, http.StatusOK, `{"features":{},"LicensedModules":[]}`)
	result, err = service.GetMemberCapabilities()
	if err != nil || result.Commercial != nil || result.LicensedModules == nil || len(result.LicensedModules) != 0 || result.Features == nil {
		t.Error("empty and absent capability fields were not preserved")
	}
	service = userReadService(t, capabilitiesEndpoint, url.Values{}, http.StatusUnauthorized, "")
	if result, err := service.GetMemberCapabilities(); result != nil || !errors.Is(err, route4me.InvalidStatusCode) {
		t.Error("expected the SDK status error")
	}
	service = userReadService(t, capabilitiesEndpoint, url.Values{}, http.StatusOK, "{")
	if result, err := service.GetMemberCapabilities(); result != nil || err == nil {
		t.Error("expected a JSON decoding error")
	}
}

func ExampleService_GetMemberCapabilities() {
	service, closeServer := userReadExample(capabilitiesEndpoint, url.Values{},
		`{"features":{"sample":true},"travelModes":{"D":"Driving"},"LicensedModules":["example-module"]}`)
	defer closeServer()
	capabilities, err := service.GetMemberCapabilities()
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(capabilities.TravelModes["D"], capabilities.Features["sample"])
	// Output: Driving true
}
