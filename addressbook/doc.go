// Package addressbook provides a service and models for listing, adding,
// updating, and deleting Route4Me address book contacts and legacy v4 groups.
//
// Initialize Service.Client with a route4me.Client to make requests.
// V5Service.Export and ExportByIDs submit contact export requests and preserve
// server acknowledgements without following redirects or downloading files.
// Service.AddForMember creates a legacy contact with an explicit member ID
// in both the query and JSON body, using the existing Contact fields.
// Service.GetContactsByGroup reads contacts or projected values from an existing
// legacy group, preserving search totals and query metadata.
// V5Service.GetGroups lists v5 groups; FilterByGroupRules instead returns the
// contacts matched by a supplied recursive group rule object.
// NewV5Service provides numeric-ID and area-based v5 deletion, preserving queued
// job acknowledgements separately from immediate deletion results.
// GetCustomFields retrieves v5 address-book field definitions for filtering.
// GetLocationTypes, GetLocationType, UpdateLocationType and DeleteLocationType
// access the separate v5 address-book location-type definitions.
// GetLocationsList and GetLocationsCombined POST location filters and return one
// page, preserving exact row fields and combined configuration without paging.
// GetLocationsClustering, GetLocationsHeatmap and GetLocationsTerritories POST
// the corresponding location requests and preserve geometry, numeric rows and
// territory metadata without interpreting column meanings or fetching pages.
// GetLocationsExportColumns reads the separate location export-column array;
// ExportLocations submits location filters and preserves the JSON acknowledgment
// without inferring completion or downloading a file.
// GetByID and GetByIDs retrieve v5 contacts while preserving JSON fields and
// numeric precision; the batch result also retains field names and total.
// GetClusters and GetClustersByFilter retrieve v5 address clusters with exact
// numeric geometry and counts, retaining flat and nested response shapes.
// UpdateByAreas updates contacts selected by areas and retains the response
// acknowledgment and job Location without polling or claiming completion.
// UpdateByID updates a v5 contact using an explicit path ID and JSON fields
// that retain omitted, empty, null and numeric values separately.
// ExportByAreaIDs and ExportByAreas submit exports while preserving immediate
// responses and queued job headers without polling or downloading a result.
package addressbook
