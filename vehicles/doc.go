// Package vehicles provides legacy vehicle listing and API v5 vehicle management.
//
// Initialize Service.Client with a route4me.Client to list vehicles.
// Use NewV5Service to list, get, create, update, and delete v5 vehicles or retrieve
// their latest known locations. ListPaginated retrieves a single filtered and
// sorted page. V5Vehicle keeps the v5 field types separate from the legacy model.
// UpdateCapacityProfile patches a capacity profile by its numeric identifier.
package vehicles
