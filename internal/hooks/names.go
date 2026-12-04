package hooks

// Names lists every hook Git runs from its hooks directory, as documented in githooks(5).
var Names = []string{
	"applypatch-msg",
	"pre-applypatch",
	"post-applypatch",
	"pre-commit",
	"pre-merge-commit",
	"prepare-commit-msg",
	"commit-msg",
	"post-commit",
	"pre-rebase",
	"post-checkout",
	"post-merge",
	"pre-push",
	"pre-receive",
	"update",
	"proc-receive",
	"post-receive",
	"post-update",
	"reference-transaction",
	"push-to-checkout",
	"pre-auto-gc",
	"post-rewrite",
	"sendemail-validate",
	"fsmonitor-watchman",
	"p4-changelist",
	"p4-prepare-changelist",
	"p4-post-changelist",
	"p4-pre-submit",
	"post-index-change",
}

// Recorded lists the hooks whose shims also call "devtrack hook".
var Recorded = []string{"post-commit", "post-checkout", "post-merge", "post-rewrite", "pre-push"}

// stdinHooks are the recorded hooks Git feeds on standard input.
var stdinHooks = []string{"post-rewrite", "pre-push"}
