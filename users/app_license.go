package users

import (
	"errors"
	"net/http"
)

// AppLicensePurchase describes a completed mobile-app license purchase to
// record with Route4Me. Payload is the opaque receipt string, not a JSON object.
// All eight fields are sent, including zero and empty values; the server
// validates their contents. SessionGUID, Token and Payload are sensitive.
type AppLicensePurchase struct {
	MemberID         int64  `json:"member_id"`
	SessionGUID      string `json:"session_guid"`
	DeviceID         string `json:"device_id"`
	DeviceType       string `json:"device_type"`
	SubscriptionName string `json:"subscription_name"`
	Token            string `json:"token"`
	Payload          string `json:"payload"`
	Format           string `json:"format"`
}

// RecordAppLicensePurchase records a completed purchase with a JSON POST to
// /api/member/user_license.php. It does not initiate an app-store transaction.
// The response is returned unchanged, including text or an HTTP error body;
// callers interpret it without assuming that HTTP 200 confirms a license.
// Partial reads retain their bytes and read error. The method does not retry
// or follow redirects that could replay the receipt. It uses the configured
// transport, timeout and cookie jar without changing the caller's client.
// VerifyDeviceLicense is a separate operation with its existing behavior.
func (s *Service) RecordAppLicensePurchase(purchase *AppLicensePurchase) ([]byte, error) {
	if purchase == nil {
		return nil, errors.New("users: app license purchase is required")
	}
	client := *s.Client
	httpClient := *client.Client
	httpClient.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	client.Client = &httpClient
	body, _, err := client.DoNoDecodeWithStatus(http.MethodPost, "/api/member/user_license.php", purchase)
	return body, err
}
