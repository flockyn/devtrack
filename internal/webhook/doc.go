// Package webhook signs the bodies DevTrack posts to webhooks.
//
// A webhook with a shared secret gets the [SignatureHeader] header on each
// request: "sha256=" and the hex HMAC-SHA256 of the raw body keyed with the
// secret, as GitHub signs its webhooks. The receiver computes the same value
// from the body it got and compares the two in constant time.
package webhook
