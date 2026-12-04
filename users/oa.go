package users

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/route4me/route4me-go-sdk"
)

// OABaseURL is the Route4Me OA account API host.
const OABaseURL = "https://oa.route4me.com"

// OAService manages OA accounts separately from the main member and v5 team APIs.
// Its writes use the configured API key, except CreateAPIKey, which takes an
// existing auth token. Construction performs no authentication or provisioning.
type OAService struct {
	Client *route4me.Client
}

// NewOAService creates an OA service using the default host and timeout.
func NewOAService(apiKey string) *OAService {
	return NewOAServiceWithOptions(apiKey, route4me.DefaultTimeout, OABaseURL)
}

// NewOAServiceWithOptions selects a custom OA host and HTTP timeout.
func NewOAServiceWithOptions(apiKey string, timeout time.Duration, baseURL string) *OAService {
	return &OAService{Client: route4me.NewClientWithOptions(apiKey, timeout, baseURL)}
}

// OAUserParams contains the common fields in an OA user creation request.
// Nil pointers omit fields; non-nil pointers send even empty values. The server
// validates account requirements. Passwords must not be logged.
type OAUserParams struct {
	CompanyName *string `json:"company_name,omitempty"`
	FirstName   *string `json:"first_name,omitempty"`
	LastName    *string `json:"last_name,omitempty"`
	Password    *string `json:"password,omitempty"`
	Website     *string `json:"website,omitempty"`
	Email       *string `json:"email,omitempty"`
	PhoneNumber *string `json:"phone_number,omitempty"`
}

// OAParticipantParams contains the published OA participant creation fields.
type OAParticipantParams struct {
	OAUserParams
	AffiliateUserID   *string `json:"affiliate_user_id,omitempty"`
	OriginR4MMemberID *int64  `json:"origin_r4m_member_id,omitempty"`
}

// OAVendorParams creates an OA vendor user, distinct from a vendor directory entry.
type OAVendorParams struct {
	OAUserParams
	VendorID *int64 `json:"vendor_id,omitempty"`
}

// OATelematicsConnectionParams contains the published participant connection
// body. APIKey is a provider credential, distinct from the OA request credential.
// ParticipantUserID is forwarded independently from the path argument, as in
// the published request. Nil pointers omit fields, including optional validation.
type OATelematicsConnectionParams struct {
	ParticipantUserID          *string `json:"participant_user_id,omitempty"`
	Name                       *string `json:"name,omitempty"`
	VendorID                   *int64  `json:"vendor_id,omitempty"`
	ValidateRemoteCredentials  *bool   `json:"validate_remote_credentials,omitempty"`
	APIKey                     *string `json:"api_key,omitempty"`
	VehiclePositionRefreshRate *int64  `json:"vehicle_position_refresh_rate,omitempty"`
}

// OAAPIKeyParams selects the owner of a newly created OA API key.
type OAAPIKeyParams struct {
	UserID *string `json:"user_id,omitempty"`
}

// OAResponse preserves the actual status, headers and response bytes, including
// data, metadata and credentials returned by the API. Do not log the body.
// A 2xx status is an HTTP success, not an inferred application result. Other
// statuses return this response with route4me.InvalidStatusCode. Partial reads
// retain the bytes read and return the read error. No response schema is forced.
type OAResponse struct {
	StatusCode int
	Header     http.Header
	Body       []byte
}

// CreateAPIKey creates a key using the x-auth-token header from the Linux cURL
// example. It sends no api_key query, even if the service has one configured.
// The Windows example's API-key authentication variant is not selected here.
func (s *OAService) CreateAPIKey(authToken string, params *OAAPIKeyParams) (*OAResponse, error) {
	if authToken == "" || params == nil {
		return nil, errors.New("users: OA auth token and API key fields are required")
	}
	return s.writeOA(http.MethodPost, "/api/v1/api_keys", params, authToken)
}

// CreateAdmin creates an OA administrator from the supplied fields.
func (s *OAService) CreateAdmin(params *OAUserParams) (*OAResponse, error) {
	if params == nil {
		return nil, errors.New("users: OA admin fields are required")
	}
	return s.writeOA(http.MethodPost, "/api/v1/user/admins", params, "")
}

// CreateParticipant creates an OA participant, optionally linked to an affiliate.
func (s *OAService) CreateParticipant(params *OAParticipantParams) (*OAResponse, error) {
	if params == nil {
		return nil, errors.New("users: OA participant fields are required")
	}
	return s.writeOA(http.MethodPost, "/api/v1/user/participants", params, "")
}

// CreateVendor creates an OA vendor user with the supplied vendor association.
func (s *OAService) CreateVendor(params *OAVendorParams) (*OAResponse, error) {
	if params == nil {
		return nil, errors.New("users: OA vendor fields are required")
	}
	return s.writeOA(http.MethodPost, "/api/v1/user/vendors", params, "")
}

// CreateParticipantConnection creates the participant's telematics connection.
// The optional flag controls server-side provider credential validation and is
// forwarded unchanged; the SDK makes no separate provider request.
func (s *OAService) CreateParticipantConnection(id string, params *OATelematicsConnectionParams) (*OAResponse, error) {
	if id == "" || id == "." || id == ".." || params == nil {
		return nil, errors.New("users: OA participant ID and connection fields are required")
	}
	return s.writeOA(http.MethodPost, "/api/v1/user/participants/"+url.PathEscape(id)+"/telematics-connection", params, "")
}

// SetAdminActive changes the OA administrator's is_active flag. False deactivates it.
func (s *OAService) SetAdminActive(id string, active bool) (*OAResponse, error) {
	return s.setOAActive("admins", id, active)
}

// SetAffiliateActive changes the OA affiliate's is_active flag. False deactivates it.
func (s *OAService) SetAffiliateActive(id string, active bool) (*OAResponse, error) {
	return s.setOAActive("affiliates", id, active)
}

// SetParticipantActive changes the OA participant's is_active flag. False deactivates it.
func (s *OAService) SetParticipantActive(id string, active bool) (*OAResponse, error) {
	return s.setOAActive("participants", id, active)
}

func (s *OAService) setOAActive(resource, id string, active bool) (*OAResponse, error) {
	if id == "" || id == "." || id == ".." {
		return nil, errors.New("users: OA user ID is required")
	}
	params := struct {
		Active bool `json:"is_active"`
	}{active}
	return s.writeOA(http.MethodPatch, "/api/v1/user/"+resource+"/"+url.PathEscape(id), params, "")
}

type oaRequestError struct{ cause error }

func (err *oaRequestError) Error() string { return "users: OA request failed" }
func (err *oaRequestError) Unwrap() error { return err.cause }

// Each write uses a private client copy to refuse redirects without changing
// the caller's client. There is no retry, fallback or login request.
func (s *OAService) writeOA(method, path string, params interface{}, authToken string) (*OAResponse, error) {
	if authToken == "" && s.Client.APIKey == "" {
		return nil, errors.New("users: OA API key is required")
	}
	request, err := s.newOAJSONRequest(method, path, params)
	if err != nil {
		return nil, err
	}
	if authToken != "" {
		request.Header.Set("x-auth-token", authToken)
	} else {
		request.URL.RawQuery = "api_key=" + url.QueryEscape(s.Client.APIKey)
	}
	return s.sendOA(request)
}

func (s *OAService) newOAJSONRequest(method, path string, params interface{}) (*http.Request, error) {
	body, err := json.Marshal(params)
	if err != nil {
		return nil, err
	}
	request, err := http.NewRequest(method, s.Client.BaseURL+path, bytes.NewReader(body))
	if err != nil {
		return nil, &oaRequestError{cause: err}
	}
	request.Header.Set("Content-Type", "application/json")
	return request, nil
}

func (s *OAService) sendOA(request *http.Request) (*OAResponse, error) {
	request.Header.Set("Accept", "application/json")
	client := *s.Client.Client
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := client.Do(request)
	if err != nil {
		return nil, &oaRequestError{cause: err}
	}
	defer response.Body.Close()
	result := &OAResponse{StatusCode: response.StatusCode, Header: response.Header.Clone()}
	result.Body, err = io.ReadAll(response.Body)
	if err != nil {
		return result, err
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return result, route4me.InvalidStatusCode
	}
	return result, nil
}
