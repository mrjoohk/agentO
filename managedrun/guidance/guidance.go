// Package guidance builds the guidance snapshot of a run (draft 9.2): the
// project's guidance documents as they were read, in the order they apply,
// with the hash of each and one digest over the whole. A run pins the
// snapshot when it is created (D18) and its workers get the text and echo
// the digest; the work trees do not have to sit below the documents.
package guidance

import (
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/aoagents/agent-orchestrator/managedrun/digest"
)

// Schema names the snapshot format; it is part of the digest.
const Schema = "managed-run/guidance/v1"

// DefaultMaxBytes bounds the guidance text handed to a worker.
const DefaultMaxBytes = 32 << 10

// Doc is one guidance document as read. ID is the owner's name for it (not
// a path of this PC).
type Doc struct {
	ID      string
	Content []byte
}

// Source is one document of a snapshot.
type Source struct {
	ID string `json:"id"`
	// Digest is the hash of the document's bytes as read.
	Digest digest.Digest `json:"digest"`
	Bytes  int           `json:"bytes"`
	// Included is how many bytes of the document the text carries: less
	// than its size when the size budget cut it, 0 when it did not fit.
	Included int `json:"included"`
}

// Snapshot is the guidance of one run.
type Snapshot struct {
	// Digest covers the sources in order and the text; workers echo it.
	Digest  digest.Digest `json:"digest"`
	Sources []Source      `json:"sources"`
	// Text is what the workers are given.
	Text string `json:"text"`
	// Truncated is true when the size budget cut a document.
	Truncated bool `json:"truncated"`
}

// Build makes the snapshot of docs in the given order (the order they
// apply). The text carries the documents up to maxBytes of content
// (DefaultMaxBytes when not positive); a document over the rest of the
// budget is cut at a line end and the later ones are left out, which the
// sources record. Line endings are normalized in the text only: the source
// digests are of the bytes as read. No documents: the zero Snapshot.
func Build(docs []Doc, maxBytes int) Snapshot {
	if len(docs) == 0 {
		return Snapshot{}
	}
	if maxBytes <= 0 {
		maxBytes = DefaultMaxBytes
	}
	out := Snapshot{Sources: make([]Source, 0, len(docs))}
	var text strings.Builder
	left := maxBytes
	for _, d := range docs {
		src := Source{ID: d.ID, Digest: digest.OfBytes(d.Content), Bytes: len(d.Content)}
		body := strings.ToValidUTF8(strings.ReplaceAll(string(d.Content), "\r\n", "\n"), "�")
		kept := body
		if len(kept) > left {
			// Nothing after a cut: a later document would read as if the
			// rest of this one were not there.
			kept, left = cut(kept, left), 0
			out.Truncated = true
		} else {
			left -= len(kept)
		}
		switch {
		case len(kept) == len(body):
			src.Included = src.Bytes
		default:
			src.Included = len(kept)
		}
		if kept != "" {
			text.WriteString("### " + d.ID + "\n")
			text.WriteString(kept)
			if !strings.HasSuffix(kept, "\n") {
				text.WriteString("\n")
			}
			if len(kept) < len(body) {
				text.WriteString("(이 문서는 길이 상한 때문에 여기서 잘렸다)\n")
			}
			text.WriteString("\n")
		}
		out.Sources = append(out.Sources, src)
	}
	out.Text = text.String()
	type src struct {
		ID       string        `json:"id"`
		Digest   digest.Digest `json:"digest"`
		Included int           `json:"included"`
	}
	srcs := make([]src, 0, len(out.Sources))
	for _, s := range out.Sources {
		srcs = append(srcs, src{s.ID, s.Digest, s.Included})
	}
	out.Digest = digest.MustOf(map[string]any{"schema": Schema, "sources": srcs, "text": digest.OfBytes([]byte(out.Text))})
	return out
}

// cut returns at most n bytes of s, ending at a line end when there is one
// and never inside a character.
func cut(s string, n int) string {
	if n <= 0 {
		return ""
	}
	s = s[:n]
	for len(s) > 0 && !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}
	if i := strings.LastIndexByte(s, '\n'); i >= 0 {
		return s[:i+1]
	}
	return s
}

// Changed lists the IDs of the documents that differ between two snapshots:
// another hash, added or removed. Sorted.
func Changed(a, b []Source) []string {
	was := map[string]digest.Digest{}
	for _, s := range a {
		was[s.ID] = s.Digest
	}
	var out []string
	seen := map[string]bool{}
	for _, s := range b {
		seen[s.ID] = true
		if d, ok := was[s.ID]; !ok || d != s.Digest {
			out = append(out, s.ID)
		}
	}
	for _, s := range a {
		if !seen[s.ID] {
			out = append(out, s.ID)
		}
	}
	sort.Strings(out)
	return out
}
