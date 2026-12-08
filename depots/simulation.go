package depots

import (
	"bytes"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"path"
	"strings"
)

// SimulationCSV supplies one depot simulation input from its current position.
// The SDK uses the basename of Name and leaves the reader open.
type SimulationCSV struct {
	Name    string
	Content io.Reader
}

// SimulationInput contains the two CSV uploads and text fields from the
// depot simulation request. Fields may omit settings or send empty values.
// The API key and CSV parts are supplied separately.
type SimulationInput struct {
	Depots    SimulationCSV
	Locations SimulationCSV
	Fields    map[string]string
}

// CreateSimulation submits the CSV-based POST /depots/api/v0.1/optimization/.
// Published text fields include fuel, miles, work_days, hours, drivers, avg_time,
// cost_per_vehicle_per_hour, cost_per_driver_per_hour, vehicle_cost_per_time_period,
// labor_peak_season, peak_season_start, peak_season_stop, departure_day,
// departure_time and name. The caller supplies their exact spelling and values.
// The SDK buffers the request before sending it. It returns the raw job response
// without polling or starting additional jobs.
func (s *JobService) CreateSimulation(input SimulationInput) (*Response, error) {
	if s.Client.APIKey == "" {
		return nil, errors.New("depots: an API key is required")
	}
	for field := range input.Fields {
		if field == "" || field == "api_key" || field == "depots" || field == "locations" || strings.ContainsAny(field, "\r\n") {
			return nil, errors.New("depots: invalid simulation text field")
		}
	}
	files := []struct {
		field string
		file  SimulationCSV
	}{{"depots", input.Depots}, {"locations", input.Locations}}
	for i := range files {
		file := &files[i].file
		file.Name = path.Base(strings.ReplaceAll(file.Name, "\\", "/"))
		if file.Content == nil || file.Name == "." || file.Name == ".." || file.Name == "/" || strings.ContainsAny(file.Name, "\r\n") {
			return nil, errors.New("depots: both CSV files require a filename and reader")
		}
	}

	request, err := http.NewRequest(http.MethodPost, s.Client.BaseURL+"/depots/api/v0.1/optimization/", nil)
	if err != nil {
		return nil, &jobRequestError{cause: err}
	}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("api_key", s.Client.APIKey); err != nil {
		return nil, err
	}
	for field, value := range input.Fields {
		if err := writer.WriteField(field, value); err != nil {
			return nil, err
		}
	}
	for _, item := range files {
		part, err := writer.CreateFormFile(item.field, item.file.Name)
		if err != nil {
			return nil, err
		}
		if _, err := io.Copy(part, item.file.Content); err != nil {
			return nil, err
		}
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	request.Body = io.NopCloser(&body)
	request.ContentLength = int64(body.Len())
	request.Header.Set("Content-Type", writer.FormDataContentType())
	return doDepotRequest(s.Client.Client, request)
}
