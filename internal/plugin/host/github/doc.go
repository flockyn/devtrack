// Package github is the code host plugin for github.com and GitHub
// Enterprise Server, through its REST API.
//
// A [[hosts]] section of type github gives a token, sent as a Bearer token,
// and for GitHub Enterprise Server its base URL; the API is then under
// /api/v3. Without a url the host is github.com and its API api.github.com.
//
// Requests time out after 30 seconds.
package github
