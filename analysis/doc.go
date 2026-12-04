// Package analysis reads existing Route4Me OA analysis summaries, monitoring
// data and reports, and returns report-download bytes without writing files.
// It uses the published https://oa.route4me.com host by default and supports a
// configured HTTP client and base URL. Every method uses the api_key query
// variant shown in the pinned and current public cURL requests. Some report and
// original-route schemas also list token/original-key fields; this package does
// not infer those authentication flows or claim they are interchangeable.
// Responses retain HTTP status, copied headers and unchanged bytes. A successful
// HTTP status is not interpreted as successful analysis or a completed report.
// No computation, polling, pagination, redirect or authentication exchange is
// performed. Examples use synthetic in-memory responses only.
package analysis
