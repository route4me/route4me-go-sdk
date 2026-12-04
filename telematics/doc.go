// Package telematics provides vendor listings, lookups, searches, comparisons,
// and legacy v4 member registration and connection management.
//
// Create a TelematicsService with NewTelematicsService or
// NewTelematicsServiceWithOptions to select its client settings.
// ConnectionService uses the main Route4Me API host for v4 connections; it does
// not use the vendor catalog host. RegisterMember returns the member API token
// needed for its connection operations.
// GetVendorsInfo reads account-level v4 vendors with only the member token,
// preserving credential metadata separately from public vendor catalog models.
// GatewayService lists and looks up connections on the production gateway using
// an existing API token, separately from the legacy v4 service.
// GetVehicleInfo, GetVehicleTracking and GetVehiclesInfo read the gateway's info
// resources and retain raw responses without imposing provider field types.
// Its vehicle and location reads preserve complete gateway response bytes.
// ResyncVehicles submits the published GET resync request without retries or
// polling; an acknowledgment does not establish synchronization completion.
package telematics
