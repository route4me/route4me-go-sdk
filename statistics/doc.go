// Package statistics reads grouped OA counts for tracks, analyses, depots,
// routes, destinations, stops and telematics connections.
//
// Construct a Service with NewService or NewServiceWithOptions. Queries require
// explicit from_ts and trim_ts bounds; optional grouping and filter strings are
// forwarded without inferred dates, units or defaults. Responses retain exact
// counters, unchanged time labels and the original JSON for unknown fields.
package statistics
