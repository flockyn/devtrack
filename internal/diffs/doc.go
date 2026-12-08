// Package diffs records what a commit changed, filtered on the workstation,
// so the report's LLM can say what the work did and not only repeat commit
// subjects.
//
// # Modes
//
// A [Capturer] records a commit in one of three modes: off records nothing;
// stats records the message body and each changed file's path with its
// added and removed line counts; lines records stats plus the changed lines,
// without context lines, after the filters. A merge records nothing.
//
// It reads the commit with one git call, git show with --numstat and, for
// lines, a patch with no context lines, and stops git once more changed lines
// than MaxLines are read: the commit is then recorded as stats, as it is when
// the time runs out after the line counts were read. Without the line counts
// it records nothing and returns the error.
//
// # Filters
//
// A file keeps only its path and counts, marked skipped with the reason,
// when its path matches a built-in pattern or one of Exclude, ignoring case:
// "secret file" (.env*, *.env, *.pem, *.key, *.p12, *.pfx, *.jks,
// *secret* and *credential* as a file or folder name, *.tfvars,
// *.tfvars.json, id_rsa*, id_ed25519*, id_ecdsa*, id_dsa*, .npmrc, .netrc,
// .pypirc), "config" (config/**, deploy/**, k8s/**), "lock file" (*.lock,
// go.sum, package-lock.json, npm-shrinkwrap.json, pnpm-lock.yaml, *.lockb),
// "vendored" (vendor/**, node_modules/**), "excluded", or "docs" for
// documentation (*.md, *.rst, *.adoc, *.txt, README*, CHANGELOG*, docs/**),
// so a docs-only commit still shows as work. A pattern without
// "/" matches the file name; any other matches the path from any of its
// folders, "**" matching any number of folders. A binary file, as git's
// line counts tell, is skipped as "binary", and in lines mode a file with
// "generated" or "do not edit" in its first five lines in the working tree,
// or for a deleted file in its first hunk, as "generated". A skipped file's
// lines are not counted towards MaxLines.
//
// In a file of a known language, by its extension or name, comment-only
// lines are left out and counted in the file's comments: "//" and "/* … */"
// in C-like languages and CSS, also "#" in PHP but for "#[" attributes, "#"
// in shell, Ruby, YAML, TOML and the like, "#" and docstrings in Python, "--"
// and "/* … */" in SQL and Haskell, "--" and "--[[ … ]]" in Lua, "<!-- … -->"
// in HTML and XML, and all of "//", "/* … */" and "<!-- … -->" in Vue and
// Svelte components. A code line keeps its code without a
// trailing comment; markers inside string literals are not comments, "#"
// starts one only at the line's start or after a space, and a Python
// triple-quoted string is a docstring only where a statement starts.
// Block comments are followed through the whole file when the working
// tree holds the commit's added lines where the hunks say; the old file is
// that file with the hunks undone. Otherwise a hunk side past the first
// line may start inside a block comment, so its lines count as comments
// until a block's end. A hunk left without lines is dropped; files of an
// unknown language keep their lines.
//
// Each kept line, hunk header, path and the body then go through the secret
// filter, which replaces each match with [Redacted]: tokens and keys of
// common providers (AWS, GitHub, GitLab, Slack, Stripe, Google, OpenAI and
// Anthropic, npm, Telegram, SendGrid), JWTs, private key blocks (their lines
// between BEGIN and END whole), the user and password of a URL, even with no
// user, a curl -u user and password, Basic and Bearer credentials, a value
// assigned to a name of a password, secret, token, key or credential, quoted
// or not, with ":" or "=" as YAML, env, properties, INI and connection
// strings write it, but for code such as a call or a comparison, email
// addresses, phone numbers written with a country code or in the US layout,
// IP addresses but for public ones read as a version, and host names where a
// host is expected: after a scheme or a user, or as the value of a host,
// server, domain or endpoint key or a Host header. Email addresses and host
// names of RFC 2606's example domains, documentation, loopback and
// unspecified IP addresses are left alone. With Strict, a file
// with any match keeps no lines and is skipped as "secret". Last, Redact
// masks the user's redaction patterns in the body, paths and lines.
//
// # Records
//
// A [Record] is one JSON line of a day's diffs file:
//
//	{"v":1,"repo":"api","sha":"9b07d4e","mode":"lines","body":"Sign out when the token is gone.","files":[{"path":"src/auth/session.go","add":4,"del":1,"comments":0,"hunks":["@@ -42 +42,4 @@ func (s *Session) Refresh() error","-\treturn s.renew(s.token)","+\tif s.token == nil {","+\t\treturn ErrSignedOut","+\t}","+\treturn s.renew(s.token)"]}]}
//
// v is the format version, sha the commit's SHA abbreviated to 7
// characters, and mode what the record holds. Each file has its path and
// line counts; a file whose lines were kept has comments, the comment-only
// lines left out, and hunks: each hunk's header line, then its removed and
// added lines with their "-" and "+". why says on the workstation why the
// mode applied and is left out of what is pushed. [Encode] writes a record
// as one line without escaping <, > and &; [Decode] reads a file back,
// skipping lines that are not version 1 records, keeping the last record of
// a repo and SHA in the place of its first, and refusing a newer version.
package diffs
