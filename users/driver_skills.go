package users

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/route4me/route4me-go-sdk"
)

type driverSkillsRequestError struct{ cause error }

func (err *driverSkillsRequestError) Error() string { return "users: driver skills request failed" }
func (err *driverSkillsRequestError) Unwrap() error { return err.cause }
func (err *driverSkillsRequestError) Timeout() bool {
	var timeout interface{ Timeout() bool }
	return errors.As(err.cause, &timeout) && timeout.Timeout()
}

// AddSkillsToDriver patches custom_data.driver_skills for one team member.
// It joins the nonempty skills slice with commas exactly as the .NET reference:
// order, duplicates, whitespace, embedded commas and empty entries are retained.
// A single empty string sends an explicit empty driver_skills value. The slice
// is not changed, and no existing skills or custom data are fetched or merged.
// The method does not create or optimize a route. It retains the configured
// host, transport and timeout, and refuses redirects without changing the client.
func (s *V5Service) AddSkillsToDriver(id int64, skills []string) (*TeamUser, error) {
	if id <= 0 {
		return nil, errors.New("users: a positive member ID is required")
	}
	if len(skills) == 0 {
		return nil, errors.New("users: at least one driver skill entry is required")
	}
	var input struct {
		CustomData struct {
			DriverSkills string `json:"driver_skills"`
		} `json:"custom_data"`
	}
	input.CustomData.DriverSkills = strings.Join(skills, ",")
	body, err := json.Marshal(input)
	if err != nil {
		return nil, &driverSkillsRequestError{cause: err}
	}
	request, err := http.NewRequest(http.MethodPatch, s.Client.BaseURL+teamUsersEndpoint+"/"+strconv.FormatInt(id, 10), bytes.NewReader(body))
	if err != nil {
		return nil, &driverSkillsRequestError{cause: err}
	}
	request.GetBody = nil
	request.URL.RawQuery = "api_key=" + url.QueryEscape(s.Client.APIKey)
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Content-Type", "application/json")
	client := *s.Client.Client
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := client.Do(request)
	if err != nil {
		return nil, &driverSkillsRequestError{cause: err}
	}
	defer response.Body.Close()
	data, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, &driverSkillsRequestError{cause: err}
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, route4me.InvalidStatusCode
	}
	var result teamUserLookup
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, &driverSkillsRequestError{cause: err}
	}
	return result.user, nil
}
