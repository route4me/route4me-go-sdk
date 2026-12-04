// Package facilities provides v5 facility reads, type lookups, updates and
// deletion. It uses https://wh.route4me.com/modules by default; callers may
// select another documented base and supply their own HTTP client. Requests
// authenticate with api_key in the query, without adding format or a request
// body to reads/deletes. List returns one page, including navigation metadata.
// Update and Delete change the selected facility; examples use only synthetic
// in-memory responses. Error strings exclude request URLs and response bodies.
// HTTPError.Body can contain account data and should not be logged.
package facilities
