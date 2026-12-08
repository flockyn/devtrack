package diffs

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Sample secrets are built from parts so the source holds none whole.
var (
	ghToken     = "gh" + "p_" + strings.Repeat("Ab3", 12)
	ghPAT       = "github" + "_pat_" + strings.Repeat("x9Y", 10)
	glToken     = "gl" + "pat-" + strings.Repeat("Zq7", 7)
	awsKey      = "AK" + "IA" + strings.Repeat("Q7", 8)
	slackToken  = "xo" + "xb-" + strings.Repeat("1234-", 3) + "abcdef"
	stripeKey   = "sk" + "_live_" + strings.Repeat("Pq4", 8)
	googleKey   = "AI" + "za" + strings.Repeat("Sy-x_", 7)
	openaiKey   = "sk" + "-proj-" + strings.Repeat("Hj8", 10)
	jwt         = "ey" + "JhbGciOiJIUzI1NiJ9." + "ey" + "JzdWIiOiIxMjM0NTY3ODkwIn0." + "dozjgNryP4J3jVmNHl0w5N_XgL0n3I9PlFUP0THsR8U"
	privateKey  = "-----BEGIN " + "RSA PRIVATE KEY-----"
	keyBody     = strings.Repeat("MIIEowIBAAKCAQEA", 4)
	privateEnd  = "-----END " + "RSA PRIVATE KEY-----"
	dbURL       = "postgres://app:" + "hunter2" + "@db.example.com:5432/shop"
	passwordSet = `password = "` + "s3cr3t-value" + `"`
	envToken    = "API_TOKEN=" + "abc123def456"
	plainPass   = "hunter2" + "xyz"
	awsSecret   = "wJalrXUtnFEMI" + "/K7MDENG/bPxRfiCY" + "EXAMPLEKEY"
)

func TestMaskSecretsMasksHostsInHostContexts(t *testing.T) {
	tests := map[string]struct{ line, want string }{
		"host key":            {"DB_HOST=db.ACME.COM", "DB_HOST=«redacted»"},
		"quoted host key":     {`"server": "sql01.corp.acme.de",`, `"server": "«redacted»",`},
		"Host header":         {"Host: api.acme.de", "Host: «redacted»"},
		"country-code URL":    {"see https://build.Acme.co.id/x", "see https://«redacted»/x"},
		"after a masked user": {"ssh://«redacted»@build.acme.dev:22", "ssh://«redacted»@«redacted»:22"},
		"private IP":          {"version = 10.1.2.3", "version = «redacted»"},
		"public IP":           {"ip=52.1.2.3", "ip=«redacted»"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			got, found := maskSecrets(tt.line)
			assert.Equal(t, tt.want, got)
			assert.True(t, found)
		})
	}
}

func TestMaskSecretsLeavesCodeThatLooksLikeAHostAlone(t *testing.T) {
	for _, line := range []string{
		`logger.info("saved order")`,
		"self.app.run()",
		"ctx.app.use(router)",
		`import "github.com/acme/billing/internal/ledger"`,
		`	"github.com/acme/billing/internal/ledger"`,
		`const version = "2.10.3.4"`,
		`pkg==2.10.3.4`,
		`release("v2.10.3.4")`,
		"user.profile.site.url",
	} {
		got, found := maskSecrets(line)
		assert.Equal(t, line, got)
		assert.False(t, found, line)
	}
}

func TestCaptureStrictKeepsCodeThatLooksLikeAHost(t *testing.T) {
	dir := newRepo(t)
	sha := commit(t, dir, map[string]string{"log.go": "package log\n\nimport \"github.com/acme/x\"\n\nfunc f() { logger.info(\"saved\") }\n"}, "log")

	r := capture(t, Capturer{Mode: ModeLines, MaxLines: 400, Strict: true}, dir, sha)

	require.NotNil(t, r)
	require.Len(t, r.Files, 1)
	assert.Empty(t, r.Files[0].Skipped)
	assert.Contains(t, r.Files[0].Hunks, "+func f() { logger.info(\"saved\") }")
}

func TestMaskSecretsMasksUnquotedSecrets(t *testing.T) {
	tests := map[string]struct{ line, want string }{
		"compose variable":   {"      POSTGRES_PASSWORD: " + plainPass, "      POSTGRES_PASSWORD: «redacted»"},
		"YAML":               {"password: " + plainPass, "password: «redacted»"},
		"properties":         {"spring.datasource.password=" + plainPass, "spring.datasource.password=«redacted»"},
		"INI":                {"aws_secret_access_key = " + awsSecret, "aws_secret_access_key = «redacted»"},
		"key=value DSN":      {`"host=db user=app password=` + plainPass + `"`, `"host=db user=app password=«redacted»"`},
		"ADO.NET string":     {"Server=db;Pwd=" + plainPass + ";", "Server=db;Pwd=«redacted»;"},
		"URL without user":   {"redis://:" + plainPass + "@cache:6379", "redis://«redacted»@cache:6379"},
		"curl user":          {"curl -u admin:" + plainPass + " https://x", "curl -u «redacted» https://x"},
		"basic auth header":  {"-H 'Authorization: Basic " + "YWRtaW46" + "aHVudGVy'", "-H 'Authorization: Basic «redacted»'"},
		"bearer token":       {"Authorization: Bearer " + "abc123" + "def456", "Authorization: Bearer «redacted»"},
		"dashed key":         {"api-key: " + plainPass, "api-key: «redacted»"},
		"private key name":   {"PRIVATE.KEY=" + plainPass, "PRIVATE.KEY=«redacted»"},
		"quoted private key": {`"private_key": "` + plainPass + `"`, `"private_key": "«redacted»"`},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			got, found := maskSecrets(tt.line)
			assert.Equal(t, tt.want, got)
			assert.True(t, found)
		})
	}
}

func TestMaskSecretsMasksEachKind(t *testing.T) {
	tests := map[string]struct{ line, want string }{
		"GitHub token":        {"token: " + ghToken, "token: «redacted»"},
		"GitHub fine-grained": {"t := " + ghPAT, "t := «redacted»"},
		"GitLab token":        {"t := " + glToken, "t := «redacted»"},
		"AWS key":             {"id = " + awsKey, "id = «redacted»"},
		"Slack token":         {"hook(" + slackToken + ")", "hook(«redacted»)"},
		"Stripe key":          {"Stripe(" + stripeKey + ")", "Stripe(«redacted»)"},
		"Google key":          {"key=" + googleKey, "key=«redacted»"},
		"OpenAI key":          {"use " + openaiKey, "use «redacted»"},
		"JWT":                 {"Bearer " + jwt, "Bearer «redacted»"},
		"private key":         {privateKey, "«redacted»"},
		"connection string":   {`dsn := "` + dbURL + `"`, `dsn := "postgres://«redacted»@db.example.com:5432/shop"`},
		"password":            {passwordSet, `password = "«redacted»"`},
		"secret in a map":     {`"client_secret": "` + "abc123xyz" + `",`, `"client_secret": "«redacted»",`},
		"env assignment":      {envToken, "API_TOKEN=«redacted»"},
		"email":               {"owner := \"jane.doe@acme.io\"", "owner := \"«redacted»\""},
		"phone":               {"call +62 812-3456-7890 now", "call «redacted» now"},
		"US phone":            {"tel: (415) 555-0132", "tel: «redacted»"},
		"IPv4":                {"addr := \"10.20.30.40:8080\"", "addr := \"«redacted»:8080\""},
		"IPv6":                {"ip 2a00:1450:4001:0829:0000:0000:0000:200e", "ip «redacted»"},
		"hostname":            {`url := "https://api.acme.io/v1"`, `url := "https://«redacted»/v1"`},
		"internal host":       {"host: billing.corp", "host: «redacted»"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			got, found := maskSecrets(tt.line)
			assert.Equal(t, tt.want, got)
			assert.True(t, found)
		})
	}
}

func TestMaskSecretsLeavesOrdinaryCodeAlone(t *testing.T) {
	for _, line := range []string{
		"if s.token == nil {",
		"token := s.renew(ctx)",
		"return fmt.Sprintf(\"%s:%d\", host, port)",
		"password := r.FormValue(\"password\")",
		"user.email = form.email",
		"const version = \"1.2.3\"",
		"url := \"https://api.example.com/v1\"",
		"from := \"noreply@example.com\"",
		"listen(\"127.0.0.1:8080\")",
		"addr := \"192.0.2.10\"",
		"System.Net.Http",
		"var timeout = 30 * time.Second",
		"total := 1234567890",
		"password := hash(x)",
		"if cfg.Password == \"\" {",
		"token = os.Getenv(\"TOKEN\")",
		"password: null",
		"req.Header.Set(\"Authorization\", \"Bearer \"+token)",
	} {
		got, found := maskSecrets(line)
		assert.Equal(t, line, got)
		assert.False(t, found, line)
	}
}

func TestMaskHunksMasksAPrivateKeyBlock(t *testing.T) {
	hunks := []string{"@@ -0,0 +1,3 @@", "+" + privateKey, "+" + keyBody, "+" + privateEnd}
	got, found := maskHunks(hunks)
	assert.True(t, found)
	assert.Equal(t, []string{"@@ -0,0 +1,3 @@", "+«redacted»", "+«redacted»", "+«redacted»"}, got)
}

func TestCaptureMasksSecretsInLinesAndBody(t *testing.T) {
	dir := newRepo(t)
	sha := commit(t, dir, map[string]string{"client.go": "package client\n\nvar dsn = \"" + dbURL + "\"\n"},
		"feat: connect", "Ask jane.doe@acme.io for access.")

	r := capture(t, Capturer{Mode: ModeLines, MaxLines: 400}, dir, sha)

	require.NotNil(t, r)
	assert.Equal(t, "Ask «redacted» for access.", r.Body)
	assert.Contains(t, r.Files[0].Hunks, "+var dsn = \"postgres://«redacted»@db.example.com:5432/shop\"")
}

func TestCaptureMasksSecretsInPaths(t *testing.T) {
	dir := newRepo(t)
	sha := commit(t, dir, map[string]string{"clients/jane.doe@acme.io/notes.go": "package notes\n"}, "add")

	r := capture(t, Capturer{Mode: ModeLines, MaxLines: 400}, dir, sha)

	require.NotNil(t, r)
	require.Len(t, r.Files, 1)
	assert.Equal(t, "clients/«redacted»/notes.go", r.Files[0].Path)
	assert.Equal(t, []string{"@@ -0,0 +1 @@", "+package notes"}, r.Files[0].Hunks)
}

func TestCaptureStrictDropsTheHunksOfAFileWithASecret(t *testing.T) {
	dir := newRepo(t)
	sha := commit(t, dir, map[string]string{
		"client.go":  "package client\n\nvar dsn = \"" + dbURL + "\"\n",
		"session.go": sessionV2,
	}, "feat: connect")

	r := capture(t, Capturer{Mode: ModeLines, MaxLines: 400, Strict: true}, dir, sha)

	require.NotNil(t, r)
	require.Len(t, r.Files, 2)
	assert.Equal(t, File{Path: "client.go", Add: 3, Skipped: "secret"}, r.Files[0])
	assert.NotEmpty(t, r.Files[1].Hunks)
}
