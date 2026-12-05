// Package gdrive is the output plugin that keeps the report in Google Drive.
//
// [Authorize] runs Google's sign-in for installed apps with the user's own
// OAuth client (client_id and client_secret of the [[outputs]] section): it
// opens the consent page, takes the redirect on a loopback address
// (http://127.0.0.1:<port>) and proves the code with PKCE. The scope is
// drive.file, so DevTrack sees only the files it made. The refresh token is
// kept in the state dir, readable only by the user.
//
// Publish keeps one file per report period, named after the report file
// with a .docx or .md extension (format; docx converts with package docx).
// The folder is a filename pattern rendered for the report's day, such as
// Activity/{{.ISOYear}}; its folders are found by name or made. The first
// upload creates the file and stores its id in the state dir; later runs
// update that file in place, even if the user moved or renamed it, and
// create it again only when Drive no longer has it. Uploads are multipart:
// the metadata and the content in one request. A run without a report sends
// nothing.
//
// Archive uploads a year's archive zip into the folder archive under the
// folder root: the folder's leading names up to the first one with a
// template, so Activity/{{.ISOYear}} archives into Activity/archive.
package gdrive
