package depots

import (
	"bytes"
	"errors"
	"mime/multipart"
	"net/http"
	"net/url"
)

// JobUpdate contains the optional decimal text fields for a depot job.
// A nil pointer omits a field. Non-nil values are sent verbatim.
type JobUpdate struct {
	FuelCostPerGallon *string
	AnnualInflation   *string
	MilesPerGallon    *string
}

// DepotUpdate contains the name and optional cost fields for one depot.
// Cost fields use the same omission and text semantics as JobUpdate.
type DepotUpdate struct {
	Name                  string
	CostPerDriverPerHour  *string
	CostPerVehiclePerHour *string
	OnetimeFee            *string
	RecurringFee          *string
}

// Delete sends one bodyless DELETE to /depots/api/v0.1/jobs/{id}.
// The API documents a 204 acknowledgment. Response retains the actual status.
func (s *JobService) Delete(id string) (*Response, error) {
	path, err := s.mutationURL("/depots/api/v0.1/jobs/", id)
	if err != nil {
		return nil, err
	}
	request, err := http.NewRequest(http.MethodDelete, path, nil)
	if err != nil {
		return nil, &jobRequestError{cause: err}
	}
	request.URL.RawQuery = "api_key=" + url.QueryEscape(s.Client.APIKey)
	return doDepotRequest(s.Client.Client, request)
}

// Update sends the job fields and API key in a multipart PUT to the singular
// job resource. No settings are defaulted or converted to floating point.
func (s *JobService) Update(id string, update JobUpdate) (*Response, error) {
	return s.putFields("/depots/api/v0.1/job/", id, []depotFormField{
		{"fuel_cost_per_gallon", update.FuelCostPerGallon},
		{"annual_inflation", update.AnnualInflation},
		{"miles_per_gallon", update.MilesPerGallon},
	})
}

// UpdateDepot updates one depot on the apps host. The name is required.
// Response preserves the body even when the API returns a non-JSON error.
func (s *JobService) UpdateDepot(id string, update DepotUpdate) (*Response, error) {
	if update.Name == "" {
		return nil, errors.New("depots: a depot name is required")
	}
	return s.putFields("/depots/api/v0.1/depot/", id, []depotFormField{
		{"name", &update.Name},
		{"cost_per_driver_per_hour", update.CostPerDriverPerHour},
		{"cost_per_vehicle_per_hour", update.CostPerVehiclePerHour},
		{"onetime_fee", update.OnetimeFee},
		{"recurring_fee", update.RecurringFee},
	})
}

func (s *JobService) mutationURL(prefix, id string) (string, error) {
	if id == "" || id == "." || id == ".." {
		return "", errors.New("depots: a valid resource ID is required")
	}
	if s.Client.APIKey == "" {
		return "", errors.New("depots: an API key is required")
	}
	return s.Client.BaseURL + prefix + url.PathEscape(id), nil
}

type depotFormField struct {
	name  string
	value *string
}

func (s *JobService) putFields(prefix, id string, fields []depotFormField) (*Response, error) {
	path, err := s.mutationURL(prefix, id)
	if err != nil {
		return nil, err
	}
	request, err := newDepotFormRequest(http.MethodPut, path, "api_key", s.Client.APIKey, fields)
	if err != nil {
		return nil, err
	}
	return doDepotRequest(s.Client.Client, request)
}

func newDepotFormRequest(method, path, requiredName, requiredValue string, fields []depotFormField) (*http.Request, error) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField(requiredName, requiredValue); err != nil {
		return nil, err
	}
	for _, field := range fields {
		if field.value != nil {
			if err := writer.WriteField(field.name, *field.value); err != nil {
				return nil, err
			}
		}
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	request, err := http.NewRequest(method, path, &body)
	if err != nil {
		return nil, &jobRequestError{cause: err}
	}
	request.GetBody = nil
	request.Header.Set("Content-Type", writer.FormDataContentType())
	return request, nil
}
