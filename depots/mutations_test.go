package depots_test

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/depots"
)

const mutationKey = "synthetic +&? key"

func depotMutationFixture(method, path string, form url.Values, status int, payload string) (*depots.JobService, *int, *jobReadBody) {
	service := depots.NewJobServiceWithOptions(mutationKey, 0, "https://example.invalid/prefix")
	body := &jobReadBody{Reader: strings.NewReader(payload)}
	calls := 0
	service.Client.Client.Transport = depotTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Body != nil {
			defer r.Body.Close()
		}
		if calls != 1 || r.URL.Scheme != "https" || r.URL.Host != "example.invalid" || r.URL.EscapedPath() != "/prefix"+path || r.Method != method || r.GetBody != nil {
			return nil, errors.New("unexpected depot mutation")
		}
		if form == nil {
			if r.Body != nil || r.URL.RawQuery != (url.Values{"api_key": {mutationKey}}).Encode() || r.Header.Get("Content-Type") != "" {
				return nil, errors.New("unexpected depot deletion")
			}
		} else {
			if r.URL.RawQuery != "" || r.Body == nil {
				return nil, errors.New("unexpected depot update query or body")
			}
			if err := r.ParseMultipartForm(4096); err != nil {
				return nil, err
			}
			defer r.MultipartForm.RemoveAll()
			if len(r.MultipartForm.File) != 0 || !reflect.DeepEqual(url.Values(r.MultipartForm.Value), form) {
				return nil, errors.New("unexpected depot form fields")
			}
		}
		return &http.Response{StatusCode: status, Header: http.Header{"Location": {"https://unused.invalid/"}}, Body: body, Request: r}, nil
	})
	return service, &calls, body
}

func TestDepotJobMutations(t *testing.T) {
	zero, empty, precise := "0", "", "1.23000000000000000001"
	for _, tc := range []struct {
		name, method, path string
		form               url.Values
		call               func(*depots.JobService, string) (*depots.Response, error)
	}{
		{"delete", http.MethodDelete, "/depots/api/v0.1/jobs/", nil, (*depots.JobService).Delete},
		{"job", http.MethodPut, "/depots/api/v0.1/job/", url.Values{"api_key": {mutationKey}, "fuel_cost_per_gallon": {precise}, "annual_inflation": {empty}, "miles_per_gallon": {zero}},
			func(s *depots.JobService, id string) (*depots.Response, error) {
				return s.Update(id, depots.JobUpdate{FuelCostPerGallon: &precise, AnnualInflation: &empty, MilesPerGallon: &zero})
			}},
		{"job omitted", http.MethodPut, "/depots/api/v0.1/job/", url.Values{"api_key": {mutationKey}},
			func(s *depots.JobService, id string) (*depots.Response, error) {
				return s.Update(id, depots.JobUpdate{})
			}},
		{"depot", http.MethodPut, "/depots/api/v0.1/depot/", url.Values{"api_key": {mutationKey}, "name": {"North & 雪"}, "cost_per_driver_per_hour": {zero}, "cost_per_vehicle_per_hour": {empty}, "onetime_fee": {precise}},
			func(s *depots.JobService, id string) (*depots.Response, error) {
				return s.UpdateDepot(id, depots.DepotUpdate{Name: "North & 雪", CostPerDriverPerHour: &zero, CostPerVehiclePerHour: &empty, OnetimeFee: &precise})
			}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, status := range []int{200, 204, 307, 422} {
				payload := "synthetic response"
				if status == 204 {
					payload = ""
				}
				service, calls, body := depotMutationFixture(tc.method, tc.path+"a%2Fb%20%3F", tc.form, status, payload)
				got, err := tc.call(service, "a/b ?")
				if got == nil || got.StatusCode != status || string(got.Body) != payload || *calls != 1 || body.closed != 1 ||
					(status >= 300 && !errors.Is(err, route4me.InvalidStatusCode)) || (status < 300 && err != nil) {
					t.Fatalf("unexpected result for HTTP %d: %v", status, err)
				}
			}
			service, calls, _ := depotMutationFixture(tc.method, tc.path, tc.form, 200, "")
			for _, id := range []string{"", ".", ".."} {
				if _, err := tc.call(service, id); err == nil {
					t.Fatal("missing or ambiguous ID accepted")
				}
			}
			service.Client.APIKey = ""
			if _, err := tc.call(service, "a"); err == nil || *calls != 0 {
				t.Fatal("invalid request reached transport")
			}
		})
	}
	service, calls, _ := depotMutationFixture(http.MethodPut, "", nil, 200, "")
	if _, err := service.UpdateDepot("a", depots.DepotUpdate{}); err == nil || *calls != 0 {
		t.Fatal("missing depot name reached transport")
	}
}

func ExampleJobService_Delete() {
	service, _, _ := depotMutationFixture(http.MethodDelete, "/depots/api/v0.1/jobs/17", nil, 204, "")
	response, err := service.Delete("17")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(response.StatusCode)
	// Output: 204
}

func ExampleJobService_Update() {
	fuel := "1.25"
	service, _, _ := depotMutationFixture(http.MethodPut, "/depots/api/v0.1/job/17",
		url.Values{"api_key": {mutationKey}, "fuel_cost_per_gallon": {fuel}}, 200, "")
	response, err := service.Update("17", depots.JobUpdate{FuelCostPerGallon: &fuel})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(response.StatusCode)
	// Output: 200
}

func ExampleJobService_UpdateDepot() {
	fee := "0"
	service, _, _ := depotMutationFixture(http.MethodPut, "/depots/api/v0.1/depot/9",
		url.Values{"api_key": {mutationKey}, "name": {"North"}, "recurring_fee": {fee}}, 200, "")
	response, err := service.UpdateDepot("9", depots.DepotUpdate{Name: "North", RecurringFee: &fee})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(response.StatusCode)
	// Output: 200
}
