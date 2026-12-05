// Package remote talks to n8n in remote mode: it calls the webhook that
// runs the summary there, and polls for the user's VPN decision.
//
// # Webhook
//
// After the daily push, [Client.Notify] POSTs the day to [pipeline.remote]
// webhook as JSON. The body is versioned; version 1 is:
//
//	{
//	  "v": 1,                      // payload version
//	  "day": "2026-03-02",         // the run's day, YYYY-MM-DD
//	  "events": 5,                 // the day's event count
//	  "repos": [                   // the day's repos by alias, with their branches
//	    {"name": "api", "branches": ["main", "feature/login"]}
//	  ],
//	  "lookup": {
//	    "changes": 2,              // merge and pull requests found
//	    "notes": ["..."]           // hosts skipped and why
//	  }
//	}
//
// The events themselves are in the log repo, pushed just before. A new
// field may be added within a version; removing or changing one makes the
// next version. With a secret set, each request carries the
// X-DevTrack-Signature header, "sha256=" and the hex HMAC-SHA256 of the raw
// body keyed with the secret; the receiver checks it before acting. Any
// status but 2xx is an error.
package remote
