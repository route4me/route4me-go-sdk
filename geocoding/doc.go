// Package geocoding provides forward, reverse, and bulk geocoding through
// Route4Me, along with address lookups through the Rapid street data API.
//
// Initialize Service.Client with a route4me.Client for geocoding requests.
// NewService and NewServiceWithOptions select the published geocoder API host.
// GetGeocodes, GeocodeAddress and BatchGeocode retain complete result fields.
// Use NewRapidService or NewRapidServiceWithOptions for street data requests.
package geocoding
