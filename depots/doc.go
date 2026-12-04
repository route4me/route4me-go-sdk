// Package depots reads individual OA depots and member depot lists.
//
// NewService uses the OA host and API-key query authentication from the public
// cURL examples. Get and List preserve response bytes, status and headers, with
// no automatic JSON conversion, redirects, authentication exchange or follow-up
// requests. These resources are separate from address-book and routing depots.
package depots
