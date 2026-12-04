package users

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
)

const reportSettingsPath = "/api/v1/report/settings"

// OAReportSettingsParams contains a user's report settings. Nil fields are
// omitted. Settings accepts a JSON object so costs, rates and future fields
// retain their exact numeric text. An empty object explicitly sends {}.
type OAReportSettingsParams struct {
	UserID      *string         `json:"user_id,omitempty"`
	Description *string         `json:"description,omitempty"`
	Settings    json.RawMessage `json:"settings,omitempty"`
}

// CreateReportSettings posts one report settings object on the OA account.
// The response retains the returned settings ID, timestamps and other fields.
func (s *OAService) CreateReportSettings(params *OAReportSettingsParams) (*OAResponse, error) {
	if params == nil {
		return nil, errors.New("users: OA report settings fields are required")
	}
	if params.Settings != nil {
		raw := bytes.TrimSpace(params.Settings)
		if len(raw) == 0 || raw[0] != '{' {
			return nil, errors.New("users: OA report settings must be a JSON object")
		}
	}
	return s.writeOA(http.MethodPost, reportSettingsPath, params, "")
}

// GetReportSettings reads one user's OA report settings by user_id.
func (s *OAService) GetReportSettings(userID string) (*OAResponse, error) {
	return s.reportSettingsForUser(http.MethodGet, userID)
}

// DeleteReportSettings deletes the OA report settings for the specified user.
// The response retains the server's acknowledgment.
func (s *OAService) DeleteReportSettings(userID string) (*OAResponse, error) {
	return s.reportSettingsForUser(http.MethodDelete, userID)
}

func (s *OAService) reportSettingsForUser(method, userID string) (*OAResponse, error) {
	if s.Client.APIKey == "" || userID == "" {
		return nil, errors.New("users: OA API key and report user ID are required")
	}
	request, err := http.NewRequest(method, s.Client.BaseURL+reportSettingsPath, nil)
	if err != nil {
		return nil, &oaRequestError{cause: err}
	}
	request.URL.RawQuery = url.Values{"api_key": {s.Client.APIKey}, "user_id": {userID}}.Encode()
	return s.sendOA(request)
}
