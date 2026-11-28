package guidance

import (
	"reflect"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/managedrun/digest"
)

func TestBuildRecordsEachDocumentAndOneDigest(t *testing.T) {
	global, project := []byte("# Global\r\nNo pushes.\r\n"), []byte("# Project\nUse pytest.")
	s := Build([]Doc{{"GLOBAL_RULES.md", global}, {"PROJECT_RULES.md", project}}, 0)
	if len(s.Sources) != 2 || s.Truncated || !s.Digest.Valid() {
		t.Fatalf("snapshot %+v", s)
	}
	// The source hash is of the bytes as read; the text has LF line ends.
	if g := s.Sources[0]; g.ID != "GLOBAL_RULES.md" || g.Digest != digest.OfBytes(global) || g.Bytes != len(global) || g.Included != g.Bytes {
		t.Fatalf("source %+v", g)
	}
	want := "### GLOBAL_RULES.md\n# Global\nNo pushes.\n\n### PROJECT_RULES.md\n# Project\nUse pytest.\n\n"
	if s.Text != want {
		t.Fatalf("text %q", s.Text)
	}
	// Deterministic, and every input moves the digest: content, order, name.
	if again := Build([]Doc{{"GLOBAL_RULES.md", global}, {"PROJECT_RULES.md", project}}, 0); again.Digest != s.Digest {
		t.Fatal("the digest is not deterministic")
	}
	for name, docs := range map[string][]Doc{
		"content": {{"GLOBAL_RULES.md", []byte("# Global\r\nPushes are fine.\r\n")}, {"PROJECT_RULES.md", project}},
		"order":   {{"PROJECT_RULES.md", project}, {"GLOBAL_RULES.md", global}},
		"name":    {{"RULES.md", global}, {"PROJECT_RULES.md", project}},
		"fewer":   {{"GLOBAL_RULES.md", global}},
		// Only the line ends differ: the text is the same, the file is not.
		"bytes": {{"GLOBAL_RULES.md", []byte("# Global\nNo pushes.\n")}, {"PROJECT_RULES.md", project}},
	} {
		if Build(docs, 0).Digest == s.Digest {
			t.Fatalf("%s: the digest did not move", name)
		}
	}
	if z := Build(nil, 0); z.Digest != "" || z.Sources != nil || z.Text != "" {
		t.Fatalf("no documents: %+v", z)
	}
}

func TestBuildCutsAtTheBudgetAndSaysSo(t *testing.T) {
	first := []byte("line one\nline two\nline three\n")
	second := []byte("never fits\n")
	s := Build([]Doc{{"A.md", first}, {"B.md", second}}, 20)
	if !s.Truncated || s.Sources[0].Included != len("line one\nline two\n") || s.Sources[1].Included != 0 || s.Sources[1].Bytes != len(second) {
		t.Fatalf("sources %+v", s.Sources)
	}
	if !strings.Contains(s.Text, "line two\n(이 문서는 길이 상한 때문에 여기서 잘렸다)") || strings.Contains(s.Text, "line three") || strings.Contains(s.Text, "B.md") {
		t.Fatalf("text %q", s.Text)
	}
	// A cut never splits a character.
	k := Build([]Doc{{"K.md", []byte("가나다라마바사")}}, 7)
	if k.Sources[0].Included != 6 || !strings.Contains(k.Text, "가나\n") {
		t.Fatalf("cut inside a character: %+v %q", k.Sources, k.Text)
	}
	// The budget is part of what the workers get, so it moves the digest.
	if Build([]Doc{{"A.md", first}, {"B.md", second}}, 0).Digest == s.Digest {
		t.Fatal("a cut snapshot has the digest of the whole one")
	}
}

func TestChanged(t *testing.T) {
	a := Build([]Doc{{"A.md", []byte("a")}, {"B.md", []byte("b")}, {"C.md", []byte("c")}}, 0).Sources
	b := Build([]Doc{{"A.md", []byte("a")}, {"B.md", []byte("b2")}, {"D.md", []byte("d")}}, 0).Sources
	if got := Changed(a, b); !reflect.DeepEqual(got, []string{"B.md", "C.md", "D.md"}) {
		t.Fatalf("changed %v", got)
	}
	if got := Changed(a, a); got != nil {
		t.Fatalf("no change: %v", got)
	}
}
