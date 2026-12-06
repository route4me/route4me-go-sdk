package users

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"

	"github.com/route4me/route4me-go-sdk"
)

// LegacyMemberFields holds a legacy member edit body, including member_id.
// Values retain their JSON types and numeric precision. Supply only the fields
// to change; an absent key is omitted, while a present key sends its value,
// including empty strings, false, zero or null. The server validates the fields.
type LegacyMemberFields map[string]json.RawMessage

type legacyMemberTransportError struct{ cause error }

func (err *legacyMemberTransportError) Error() string { return "users: legacy member request failed" }
func (err *legacyMemberTransportError) Unwrap() error { return err.cause }

// EditLegacyMember sends the JSON PUT /api/member/view_users.php published in
// the C++ and cURL examples. Those examples do not establish a response schema,
// so the response bytes are returned unchanged. HTTP 200 is accepted; other
// statuses return the body with route4me.InvalidStatusCode. Partial body reads
// return their bytes and read error. No success fields are inferred.
// The only query field is api_key. The configured HTTP client, transport,
// timeout and host are retained, with redirects disabled for this call to avoid
// replaying the write. No fallback or retry is performed. Edit remains the
// separate canonical /api.v4/user.php operation.
func (s *Service) EditLegacyMember(fields LegacyMemberFields) ([]byte, error) {
	if _, ok := fields["member_id"]; !ok {
		return nil, errors.New("users: legacy member edit requires member_id")
	}
	body, err := json.Marshal(fields)
	if err != nil {
		return nil, err
	}
	request, err := http.NewRequest(http.MethodPut, s.Client.BaseURL+userListEndpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", "application/json")
	return s.doLegacyMemberRequest(request)
}

func (s *Service) doLegacyMemberRequest(request *http.Request) ([]byte, error) {
	request.URL.RawQuery = "api_key=" + url.QueryEscape(s.Client.APIKey)
	return s.doMemberRequest(request)
}

func (s *Service) doMemberRequest(request *http.Request) ([]byte, error) {
	client := *s.Client.Client
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := client.Do(request)
	if err != nil {
		return nil, &legacyMemberTransportError{cause: err}
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		return body, err
	}
	if response.StatusCode != http.StatusOK {
		return body, route4me.InvalidStatusCode
	}
	return body, nil
}
