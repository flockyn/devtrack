// Package gdrive is the output plugin that keeps the report in Google Drive.
//
// [Authorize] runs Google's sign-in for installed apps with the user's own
// OAuth client (client_id and client_secret of the [[outputs]] section): it
// opens the consent page, takes the redirect on a loopback address
// (http://127.0.0.1:<port>) and proves the code with PKCE. The scope is
// drive.file, so DevTrack sees only the files it made. The refresh token is
// kept in the state dir, readable only by the user.
package gdrive
