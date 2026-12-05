// Package webhook is the output that posts the day's report as JSON.
//
// An [[outputs]] section with type webhook gives the url to post to and
// optionally a secret. The body is one JSON object: the day (YYYY-MM-DD), the
// report file's path in the log repo, the day's section and the whole file.
// With a secret, the request carries the body's HMAC-SHA256 signature in the
// X-DevTrack-Signature header. Each post times out after [Timeout], and any
// status other than 2xx is an error. A run without a report posts nothing.
package webhook
