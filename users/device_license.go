package users

import "net/http"

// VerifyDeviceLicense submits the device ID and type to the mobile license
// verification endpoint. It returns the raw response, which may be JSON or text.
// The endpoint can create a license record for the submitted device.
func (s *Service) VerifyDeviceLicense(deviceID, deviceType string) ([]byte, error) {
	request := &struct {
		DeviceID   string `json:"device_id"`
		DeviceType string `json:"device_type"`
		Format     string `json:"format"`
	}{DeviceID: deviceID, DeviceType: deviceType, Format: "json"}
	return s.Client.DoNoDecode(http.MethodPost, "/api/device/verify_device_license.php", request)
}
