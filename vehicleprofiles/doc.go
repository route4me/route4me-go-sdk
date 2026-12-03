// Package vehicleprofiles provides the Route4Me API v5 vehicle profile resource.
//
// Use NewService to authenticate with an API key, or NewServiceWithOptions to
// configure the timeout and base URL. Profile field pointers distinguish omitted
// fields from explicit false, zero, and empty-string values when creating or
// updating a profile. Item methods take positive integer profile IDs.
//
// The resource accepts the HTTP 200 responses documented in the public API
// schema. Other statuses return an HTTPError containing the raw response body.
// List accepts the documented array, paginated data, and results response forms.
//
// Contract references:
// https://github.com/route4me/route4me-json-schemas/blob/e050bf4101aa27336a69f1fcf2c259b69ece9d36/API5/vehicles.json
// https://github.com/route4me/route4me-json-schemas/blob/e050bf4101aa27336a69f1fcf2c259b69ece9d36/VehicleProfilesV5.json
package vehicleprofiles
