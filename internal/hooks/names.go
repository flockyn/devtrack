package hooks

// Names lists every hook Git runs from its hooks directory, as documented in githooks(5).
var Names []string

// Recorded lists the hooks whose shims also call "devtrack hook".
var Recorded []string

// stdinHooks are the recorded hooks Git feeds on standard input.
var stdinHooks []string
