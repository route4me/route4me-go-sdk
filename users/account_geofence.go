package users

import (
	"bytes"
	"errors"
	"mime/multipart"
	"net/http"
)

// AccountGeofenceSettings contains the three form fields in the published
// account geofence update. Values are form text, without unit conversion.
type AccountGeofenceSettings struct {
	Type       string
	Size       string
	TimeOnSite string
}

// UpdateAccountGeofenceSettings posts the settings to the case-sensitive
// /actions/myAccount_settings_action.php path. Configure the service's client
// with the published https://api.route4me.com host or a custom endpoint.
// The response format is unspecified. A complete HTTP 200 returns the original
// bytes. Other statuses return the bytes with route4me.InvalidStatusCode.
// A read error returns the partial bytes. The write does not follow redirects.
func (s *Service) UpdateAccountGeofenceSettings(settings AccountGeofenceSettings) ([]byte, error) {
	if s.Client.APIKey == "" {
		return nil, errors.New("users: an account API key is required")
	}
	request, err := newAccountFormRequest(s.Client.BaseURL+"/actions/myAccount_settings_action.php", [][2]string{
		{"geofence_type", settings.Type},
		{"geofence_size", settings.Size},
		{"geofence_time_on_site", settings.TimeOnSite},
	})
	if err != nil {
		return nil, &legacyMemberTransportError{cause: err}
	}
	return s.doLegacyMemberRequest(request)
}

// Each multipart request owns its encoded fields and boundary.
func newAccountFormRequest(endpoint string, fields [][2]string) (*http.Request, error) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for _, field := range fields {
		if err := writer.WriteField(field[0], field[1]); err != nil {
			return nil, err
		}
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	request, err := http.NewRequest(http.MethodPost, endpoint, &body)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", writer.FormDataContentType())
	return request, nil
}
