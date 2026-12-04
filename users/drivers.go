package users

import "net/http"

// GetDrivers reads /api/drivers/view_drivers.php using the configured API key.
// It returns the original bytes so callers can decode a JSON driver list or
// inspect a text reply. A non-200 response retains its body with
// route4me.InvalidStatusCode. Redirects are returned without following them.
func (s *Service) GetDrivers() ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, s.Client.BaseURL+"/api/drivers/view_drivers.php", nil)
	if err != nil {
		return nil, &legacyMemberTransportError{cause: err}
	}
	return s.doLegacyMemberRequest(req)
}
