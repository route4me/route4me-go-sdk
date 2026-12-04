// Package telematics provides vendor listings, lookups, searches, comparisons,
// and legacy v4 member registration and connection management.
//
// Create a TelematicsService with NewTelematicsService or
// NewTelematicsServiceWithOptions to select its client settings.
// ConnectionService uses the main Route4Me API host for v4 connections; it does
// not use the vendor catalog host. RegisterMember returns the member API token
// needed for its connection operations.
// GatewayService lists and looks up connections on the production gateway using
// an existing API token, separately from the legacy v4 service.
package telematics
