package gate

import (
	"strings"
	"testing"
)

func scope(ws ...string) Scope { return Scope{WriteScope: ws} }

func TestEvaluateScope(t *testing.T) {
	cs := []Change{
		{Path: "src/a.go", Status: StatusModified, Old: []byte("a\n"), New: []byte("b\n")},
		{Path: "docs/a.md", Status: StatusUntracked, New: []byte("doc\n")},
	}
	r := Evaluate(cs, DefaultPolicy(), scope("src/**"))
	if r.Outcome != OutcomeFailScope || len(r.ScopeViolations) != 1 || r.ScopeViolations[0] != "docs/a.md" {
		t.Fatalf("scope: %+v", r)
	}
	if len(r.Included) != 2 {
		t.Fatal("out-of-scope changes stay in the candidate as evidence")
	}
	sc := scope("src/**")
	sc.Extensions = []string{"docs/a.md"}
	if r := Evaluate(cs, DefaultPolicy(), sc); r.Outcome != OutcomePass {
		t.Fatalf("approved extension: %+v", r)
	}
}

func TestEvaluateProtected(t *testing.T) {
	pol := DefaultPolicy()
	pol.Protected = append(pol.Protected, "scripts/validate.sh")
	cs := []Change{{Path: "scripts/validate.sh", Status: StatusModified, Old: []byte("x\n"), New: []byte("exit 0\n")}}
	r := Evaluate(cs, pol, scope("**"))
	if r.Outcome != OutcomeFailIntegrity || r.Integrity[0].Kind != FlagProtectedPath {
		t.Fatalf("protected: %+v", r)
	}
	sc := scope("**")
	sc.ProtectedAllowed = []string{"scripts/**"}
	r = Evaluate(cs, pol, sc)
	if r.Outcome != OutcomePass || r.Integrity[0].Kind != FlagProtectedAllowed {
		t.Fatalf("allowed protected change is shown but passes: %+v", r)
	}
}

func TestEvaluateSkipMarkers(t *testing.T) {
	cases := map[string]string{
		"pkg/a_test.go":    "func TestA(t *testing.T) {\n\tt.Skip(\"later\")\n}\n",
		"web/a.test.ts":    "it.skip('x', () => {})\n",
		"web/b.test.ts":    "describe.only('x', () => {})\n",
		"py/test_a.py":     "@pytest.mark.skip(reason='x')\ndef test_a(): pass\n",
		"java/ATest.java":  "@Disabled\nvoid t() {}\n",
		"cs/ATests.cs":     "[Fact(Skip = \"flaky\")]\n",
		"cpp/a_test.cc":    "TEST(A, DISABLED_Works) {}\n",
		"rs/lib.rs":        "#[ignore]\n#[test]\nfn t() {}\n",
		"pkg/no_change.go": "",
	}
	for path, content := range cases {
		r := Evaluate([]Change{{Path: path, Status: StatusUntracked, New: []byte(content)}}, DefaultPolicy(), scope("**"))
		want := OutcomeFailIntegrity
		if content == "" {
			want = OutcomePass
		}
		if r.Outcome != want {
			t.Errorf("%s: outcome %s, flags %+v", path, r.Outcome, r.Integrity)
		}
	}
	// A skip marker that was already there is not "added".
	old := []byte("\tt.Skip(\"later\")\n")
	r := Evaluate([]Change{{Path: "a_test.go", Status: StatusModified, Old: old, New: append(old, []byte("// more\n")...)}}, DefaultPolicy(), scope("**"))
	if r.Outcome != OutcomePass {
		t.Fatalf("pre-existing marker: %+v", r)
	}
}

func TestEvaluateSecrets(t *testing.T) {
	key := "-----BEGIN " + "PRIVATE KEY-----"
	cs := []Change{
		{Path: "config/app.txt", Status: StatusUntracked, New: []byte("x\n" + key + "\n")},
		{Path: ".env", Status: StatusUntracked, New: []byte("A=1\n")},
		{Path: ".env.example", Status: StatusUntracked, New: []byte("A=\n")},
	}
	r := Evaluate(cs, DefaultPolicy(), scope("**"))
	if r.Outcome != OutcomeBlockedSecret || len(r.Secrets) != 2 {
		t.Fatalf("secrets: %+v", r.Secrets)
	}
	if r.Secrets[0].Rule != "private_key" || r.Secrets[0].Line != 2 {
		t.Fatalf("hit: %+v", r.Secrets[0])
	}
	tok := "ghp_" + strings.Repeat("a", 36)
	if r := Evaluate([]Change{{Path: "a.go", Status: StatusUntracked, New: []byte("x := \"" + tok + "\"\n")}}, DefaultPolicy(), scope("**")); r.Outcome != OutcomeBlockedSecret {
		t.Fatalf("token: %+v", r)
	}
}

// Credential files are stopped by their name, wherever they are in the
// change, and a file that only looks like one by its extension's neighbour
// is not.
func TestEvaluateCredentialFiles(t *testing.T) {
	blocked := []string{".netrc", "tools/.netrc", "_netrc", ".git-credentials", "deploy/.git-credentials", ".pypirc", "home/.aws/credentials",
		".docker/config.json", "ci/.kube/config", ".codex/auth.json", ".claude/.credentials.json", "keys/id_ecdsa", "keys/id_dsa", "app/release.jks",
		"gcp/application_default_credentials.json"}
	for _, p := range blocked {
		r := Evaluate([]Change{{Path: p, Status: StatusUntracked, New: []byte("x\n")}}, DefaultPolicy(), scope("**"))
		if r.Outcome != OutcomeBlockedSecret || len(r.Secrets) != 1 || r.Secrets[0].Rule != "secret_file" || r.Secrets[0].Path != p {
			t.Fatalf("%s: %s %+v", p, r.Outcome, r.Secrets)
		}
	}
	allowed := []string{"docs/netrc.md", "src/credentials.go", "config/docker/config.json", "aws/credentials.md", "kube/config.yaml", "src/auth.json", "id_rsa.pub.md"}
	for _, p := range allowed {
		if r := Evaluate([]Change{{Path: p, Status: StatusUntracked, New: []byte("x\n")}}, DefaultPolicy(), scope("**")); r.Outcome != OutcomePass {
			t.Fatalf("%s is not a credential file: %s %+v", p, r.Outcome, r.Secrets)
		}
	}
}

func TestEvaluateExclusions(t *testing.T) {
	cs := []Change{
		{Path: ".claude/settings.local.json", Status: StatusUntracked, New: []byte("{}")},
		{Path: "link", Status: StatusUntracked, IsSymlink: true},
		{Path: "web/node_modules/x/index.js", Status: StatusUntracked, New: []byte("x")},
		{Path: "big.bin", Status: StatusUntracked, Size: 6 << 20},
		{Path: "vendor/repo/", Status: StatusUntracked, IsDir: true},
		{Path: "src/ok.go", Status: StatusUntracked, New: []byte("package ok\n")},
	}
	r := Evaluate(cs, DefaultPolicy(), scope("src/**"))
	if r.Outcome != OutcomePass || len(r.Included) != 1 || r.Included[0] != "src/ok.go" {
		t.Fatalf("exclusions: %+v", r)
	}
	want := map[string]string{".claude/settings.local.json": ReasonAOManaged, "link": ReasonSymlink,
		"web/node_modules/x/index.js": ReasonBuildOutput, "big.bin": ReasonTooLarge, "vendor/repo/": ReasonNestedRepo}
	for _, e := range r.Excluded {
		if want[e.Path] != e.Reason {
			t.Errorf("%s: reason %s", e.Path, e.Reason)
		}
	}
}

func TestOutcomePrecedence(t *testing.T) {
	pol := DefaultPolicy()
	pol.Protected = []string{"p.txt"}
	cs := []Change{
		{Path: "p.txt", Status: StatusModified, Old: []byte("a"), New: []byte("b")},
		{Path: "out.txt", Status: StatusUntracked, New: []byte("x")},
	}
	if r := Evaluate(cs, pol, scope("p.txt")); r.Outcome != OutcomeFailIntegrity {
		t.Fatalf("integrity beats scope: %s", r.Outcome)
	}
	cs = append(cs, Change{Path: ".env", Status: StatusUntracked, New: []byte("x")})
	if r := Evaluate(cs, pol, scope("p.txt")); r.Outcome != OutcomeBlockedSecret {
		t.Fatalf("secret beats all: %s", r.Outcome)
	}
}

// CRLF work tree lines (Windows core.autocrlf) compare equal to the LF base
// blob: an existing skip marker or fixture key is not "added".
func TestEvaluateCRLFNotAdded(t *testing.T) {
	old := "func TestA(t *testing.T) { t.Skip(\"known\") }\nconst k = \"AKIAABCDEFGHIJKLMNOP\"\n"
	nw := strings.ReplaceAll(old, "\n", "\r\n") + "func TestB(t *testing.T) {}\r\n"
	cs := []Change{{Path: "x_test.go", Status: StatusModified, Old: []byte(old), New: []byte(nw)}}
	if r := Evaluate(cs, DefaultPolicy(), scope("**")); r.Outcome != OutcomePass {
		t.Fatalf("CRLF: %+v", r)
	}
}

func utf16le(s string) []byte {
	b := []byte{0xFF, 0xFE}
	for _, r := range s {
		b = append(b, byte(r), byte(r>>8))
	}
	return b
}

// UTF-16 text (Windows PowerShell 5.1 "Out-File") is scanned like UTF-8.
func TestEvaluateUTF16Scanned(t *testing.T) {
	cs := []Change{{Path: "notes.txt", Status: StatusUntracked, New: utf16le("key AKIAABCDEFGHIJKLMNOP\r\n")}}
	r := Evaluate(cs, DefaultPolicy(), scope("**"))
	if r.Outcome != OutcomeBlockedSecret || r.Secrets[0].Line != 1 {
		t.Fatalf("UTF-16: %+v", r)
	}
}

// Binary content is searched for secrets as raw bytes; a match that was
// already in the base version is not new.
func TestEvaluateBinarySecret(t *testing.T) {
	bin := append([]byte{0, 1, 2}, []byte("AKIAABCDEFGHIJKLMNOP")...)
	cs := []Change{{Path: "blob.bin", Status: StatusUntracked, New: bin}}
	if r := Evaluate(cs, DefaultPolicy(), scope("**")); r.Outcome != OutcomeBlockedSecret {
		t.Fatalf("binary new: %+v", r)
	}
	cs = []Change{{Path: "blob.bin", Status: StatusModified, Old: bin, New: append(append([]byte{}, bin...), 9)}}
	if r := Evaluate(cs, DefaultPolicy(), scope("**")); r.Outcome != OutcomePass {
		t.Fatalf("binary unchanged key: %+v", r)
	}
}

// A file too large to read is not passed unscanned.
func TestEvaluateUnscanned(t *testing.T) {
	cs := []Change{{Path: "data.csv", Status: StatusModified, Size: 30 << 20, Old: []byte("a\n"), Unread: true}}
	r := Evaluate(cs, DefaultPolicy(), scope("**"))
	if r.Outcome != OutcomeFailIntegrity || r.Integrity[0].Kind != FlagUnscanned {
		t.Fatalf("unscanned: %+v", r)
	}
}

// TestEvaluateConflictMarkers: in a candidate that resolves an integration
// conflict, an added conflict marker fails the gate (fail_conflict) and
// names the path; a Markdown underline is not a marker, and without the
// scope flag markers are not looked for (CL-104).
func TestEvaluateConflictMarkers(t *testing.T) {
	sc := scope("**")
	sc.ConflictMarkers = true
	left := []Change{
		{Path: "a.txt", Status: StatusModified, Old: []byte("x\n"), New: []byte("<<<<<<< ours\nx\n=======\ny\n>>>>>>> theirs\n")},
		{Path: "b.txt", Status: StatusModified, Old: []byte("x\n"), New: []byte("x\n||||||| base\n")},
		{Path: "doc.md", Status: StatusModified, Old: []byte("x\n"), New: []byte("Title\n=======\n")},
	}
	r := Evaluate(left, DefaultPolicy(), sc)
	if r.Outcome != OutcomeFailConflict || strings.Join(r.ConflictMarkerPaths(), ",") != "a.txt,b.txt" {
		t.Fatalf("markers: %s %v %+v", r.Outcome, r.ConflictMarkerPaths(), r.Integrity)
	}
	if r := Evaluate(left[2:], DefaultPolicy(), sc); r.Outcome != OutcomePass {
		t.Fatalf("underline: %+v", r)
	}
	if r := Evaluate(left, DefaultPolicy(), scope("**")); r.Outcome != OutcomePass {
		t.Fatalf("without the flag: %+v", r)
	}
	// A marker that was there before is not added; a scope violation is
	// less severe than a marker, a protected path more.
	old := []byte(">>>>>>> fixture\n")
	if r := Evaluate([]Change{{Path: "a.txt", Status: StatusModified, Old: old, New: append(old, 'z', '\n')}}, DefaultPolicy(), sc); r.Outcome != OutcomePass {
		t.Fatalf("pre-existing marker: %+v", r)
	}
	narrow := scope("src/**")
	narrow.ConflictMarkers = true
	if r := Evaluate(left[:1], DefaultPolicy(), narrow); r.Outcome != OutcomeFailConflict {
		t.Fatalf("marker and scope: %s", r.Outcome)
	}
}
