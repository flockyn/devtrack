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
