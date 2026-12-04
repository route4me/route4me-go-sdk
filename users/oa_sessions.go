package users

import (
	"bytes"
	"errors"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
)

// Login submits the supplied credentials to the OA login endpoint. The returned
// token is in the response body. The service does not store or log that token.
func (s *OAService) Login(email, password string) (*OAResponse, error) {
	fields := struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}{email, password}
	request, err := s.newOAJSONRequest(http.MethodPost, "/api/v1/user/login", fields)
	if err != nil {
		return nil, err
	}
	return s.sendOA(request)
}

// Logout sends the published bodyless OA logout request. It uses the configured
// HTTP client's cookie jar, if any, and adds no query credentials.
func (s *OAService) Logout() (*OAResponse, error) {
	request, err := http.NewRequest(http.MethodGet, s.Client.BaseURL+"/api/v1/user/logout", nil)
	if err != nil {
		return nil, &oaRequestError{cause: err}
	}
	return s.sendOA(request)
}

// ListAPIKeys reads one page of API keys with the supplied x-auth-token header.
// The body can contain credentials. Avoid logging it.
func (s *OAService) ListAPIKeys(authToken string, page *OAPage) (*OAResponse, error) {
	if authToken == "" {
		return nil, errors.New("users: an OA auth token is required")
	}
	request, err := http.NewRequest(http.MethodGet, s.Client.BaseURL+"/api/v1/api_keys", nil)
	if err != nil {
		return nil, &oaRequestError{cause: err}
	}
	request.URL.RawQuery = page.values().Encode()
	request.Header.Set("X-Auth-Token", authToken)
	return s.sendOA(request)
}

// OADraw selects a single data-table response. Draw, Start and Length are all
// required by the published operations. Zero is sent as a decimal zero.
type OADraw struct {
	Draw   int64
	Start  int64
	Length int64
}

// DrawPlainParticipants reads a single data-table page of plain participants.
func (s *OAService) DrawPlainParticipants(page OADraw) (*OAResponse, error) {
	return s.drawOA("/api/v1/user/participants/plain", page)
}

// DrawTelematicsConnections reads a single data-table page of connections.
func (s *OAService) DrawTelematicsConnections(page OADraw) (*OAResponse, error) {
	return s.drawOA("/api/v1/user/telematics-connections", page)
}

func (s *OAService) drawOA(path string, page OADraw) (*OAResponse, error) {
	if s.Client.APIKey == "" {
		return nil, errors.New("users: OA API key is required")
	}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for _, field := range []struct {
		name  string
		value int64
	}{{"draw", page.Draw}, {"start", page.Start}, {"length", page.Length}} {
		if err := writer.WriteField(field.name, strconv.FormatInt(field.value, 10)); err != nil {
			return nil, err
		}
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	request, err := http.NewRequest(http.MethodPost, s.Client.BaseURL+path, &body)
	if err != nil {
		return nil, &oaRequestError{cause: err}
	}
	request.URL.RawQuery = "api_key=" + url.QueryEscape(s.Client.APIKey)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	return s.sendOA(request)
}
