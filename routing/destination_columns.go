package routing

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/route4me/route4me-go-sdk"
)

// EditDestinationColumns saves the ordered column IDs under the supplied
// configurator key and returns the order reported by the API. Pass an empty
// non-nil slice to send an empty array. A redirect is returned as an error.
func (s *V5Service) EditDestinationColumns(key string, order []string) ([]string, error) {
	if key == "" || order == nil {
		return nil, errors.New("routing: a configurator key and a column order are required")
	}
	payload, err := json.Marshal(struct {
		Key   string   `json:"columns_configurator_key"`
		Order []string `json:"order"`
	}{key, order})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequest(http.MethodPut, s.Client.BaseURL+"/api/v5.0/route-destinations/columns", bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.URL.RawQuery = url.Values{"api_key": {s.Client.APIKey}}.Encode()
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	client := *s.Client.Client
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := client.Do(req)
	if err != nil {
		// net/http includes the credential-bearing request URL in its wrapper.
		var requestErr *url.Error
		if errors.As(err, &requestErr) {
			return nil, requestErr.Err
		}
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("routing: destination columns HTTP status %d: %w", resp.StatusCode, route4me.InvalidStatusCode)
	}
	var result struct {
		Order []string `json:"order"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, err
	}
	if result.Order == nil {
		return nil, errors.New("routing: expected the saved column order")
	}
	return result.Order, nil
}
