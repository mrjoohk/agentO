// Package testresult reads JUnit-style XML test reports and compares a
// candidate's results with the baseline (draft 10.2, REQ-019/022/023).
package testresult

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
)

// Test statuses.
const (
	Passed  = "passed"
	Failed  = "failed"
	Skipped = "skipped"
)

// Case is one test result.
type Case struct {
	ID      string `json:"id"`
	Status  string `json:"status"`
	Message string `json:"message,omitempty"`
	// Took is how long the test ran and File where it is, when the report says
	// so (B12 F88). They are not kept with the result of every test: Slowest
	// takes from them what is.
	Took time.Duration `json:"-"`
	File string        `json:"-"`
}

type xmlMsg struct {
	Message string `xml:"message,attr"`
	Body    string `xml:",chardata"`
}

type xmlCase struct {
	Name      string    `xml:"name,attr"`
	Classname string    `xml:"classname,attr"`
	Time      string    `xml:"time,attr"`
	File      string    `xml:"file,attr"`
	Failures  []xmlMsg  `xml:"failure"`
	Errors    []xmlMsg  `xml:"error"`
	Skipped   *struct{} `xml:"skipped"`
}

// ParseJUnit reads a JUnit XML report (testsuites or testsuite root, nested
// suites allowed). Test IDs are "classname::name"; without a classname the
// enclosing suite name is used. Duplicate IDs are merged: failed beats
// passed beats skipped, and their times add up.
//
// Besides UTF-8 the report may be UTF-16 (PowerShell redirection on
// Windows writes it with a byte order mark) or declare ISO-8859-1 or
// windows-1252 (older Java and .NET tools).
func ParseJUnit(r io.Reader) ([]Case, error) {
	raw, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("testresult: %w", err)
	}
	text, marked := toUTF8(raw)
	dec := xml.NewDecoder(bytes.NewReader(text))
	dec.CharsetReader = charsetReader
	if marked {
		// A byte order mark (or UTF-16 "<?") decides the encoding; the
		// declaration does not convert the text a second time.
		dec.CharsetReader = func(_ string, in io.Reader) (io.Reader, error) { return in, nil }
	}
	var suites []string
	merged := map[string]Case{}
	sawRoot := false
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("testresult: %w", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "testsuites":
				sawRoot = true
			case "testsuite":
				sawRoot = true
				suites = append(suites, attr(t, "name"))
			case "testcase":
				var xc xmlCase
				if err := dec.DecodeElement(&xc, &t); err != nil {
					return nil, fmt.Errorf("testresult: %w", err)
				}
				c := toCase(xc, suites)
				if prev, ok := merged[c.ID]; ok {
					c = worse(prev, c)
				}
				merged[c.ID] = c
			}
		case xml.EndElement:
			if t.Name.Local == "testsuite" && len(suites) > 0 {
				suites = suites[:len(suites)-1]
			}
		}
	}
	if !sawRoot {
		return nil, errors.New("testresult: no testsuite or testsuites element")
	}
	out := make([]Case, 0, len(merged))
	for _, c := range merged {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// toUTF8 converts a UTF-16 document (byte order mark, or "<?" encoded as
// UTF-16) to UTF-8 and drops a UTF-8 byte order mark. marked reports that
// the bytes themselves named the encoding; other input is returned as is.
func toUTF8(b []byte) (out []byte, marked bool) {
	le := len(b) >= 2 && (b[0] == 0xFF && b[1] == 0xFE || len(b) >= 4 && b[0] == '<' && b[1] == 0 && b[2] == '?' && b[3] == 0)
	be := len(b) >= 2 && (b[0] == 0xFE && b[1] == 0xFF || len(b) >= 4 && b[0] == 0 && b[1] == '<' && b[2] == 0 && b[3] == '?')
	switch {
	case bytes.HasPrefix(b, []byte{0xEF, 0xBB, 0xBF}):
		return b[3:], true
	case !le && !be:
		return b, false
	}
	u := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		if le {
			u = append(u, uint16(b[i])|uint16(b[i+1])<<8)
		} else {
			u = append(u, uint16(b[i])<<8|uint16(b[i+1]))
		}
	}
	if len(u) > 0 && u[0] == 0xFEFF {
		u = u[1:]
	}
	return []byte(string(utf16.Decode(u))), true
}

// cp1252 maps windows-1252 bytes 0x80-0x9F; the other bytes are Latin-1.
// Unassigned bytes keep their C1 code point, as WHATWG does.
var cp1252 = [32]rune{
	0x20AC, 0x0081, 0x201A, 0x0192, 0x201E, 0x2026, 0x2020, 0x2021, 0x02C6, 0x2030, 0x0160, 0x2039, 0x0152, 0x008D, 0x017D, 0x008F,
	0x0090, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014, 0x02DC, 0x2122, 0x0161, 0x203A, 0x0153, 0x009D, 0x017E, 0x0178,
}

// charsetReader converts the encodings ParseJUnit accepts besides UTF-8.
func charsetReader(label string, input io.Reader) (io.Reader, error) {
	label = strings.ToLower(strings.TrimSpace(label))
	switch label {
	case "utf-16", "utf-16le", "utf-16be", "us-ascii", "ascii":
		return input, nil // UTF-16 was converted before parsing
	case "iso-8859-1", "iso8859-1", "iso_8859-1", "latin1", "l1", "windows-1252", "cp1252", "x-cp1252":
	default:
		return nil, fmt.Errorf("unsupported report encoding %q", label)
	}
	b, err := io.ReadAll(input)
	if err != nil {
		return nil, err
	}
	var sb strings.Builder
	sb.Grow(len(b))
	win := strings.Contains(label, "1252")
	for _, c := range b {
		if win && c >= 0x80 && c <= 0x9F {
			sb.WriteRune(cp1252[c-0x80])
		} else {
			sb.WriteRune(rune(c))
		}
	}
	return strings.NewReader(sb.String()), nil
}

func attr(e xml.StartElement, name string) string {
	for _, a := range e.Attr {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

func toCase(xc xmlCase, suites []string) Case {
	cls := xc.Classname
	if cls == "" && len(suites) > 0 {
		cls = suites[len(suites)-1]
	}
	id := xc.Name
	if cls != "" {
		id = cls + "::" + xc.Name
	}
	c := Case{ID: id, Status: Passed, Took: seconds(xc.Time), File: xc.File}
	switch {
	case len(xc.Failures) > 0 || len(xc.Errors) > 0:
		c.Status = Failed
		msgs := append(append([]xmlMsg{}, xc.Failures...), xc.Errors...)
		c.Message = firstLine(msgs[0].Message, msgs[0].Body)
	case xc.Skipped != nil:
		c.Status = Skipped
	}
	return c
}

// seconds reads a time attribute: seconds with a decimal point, and with
// commas between the thousands from some tools. What is no such number, or no
// time a test can take, is 0.
func seconds(s string) time.Duration {
	f, err := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(s), ",", ""), 64)
	if err != nil || !(f > 0 && f < 1e6) {
		return 0
	}
	return time.Duration(f * float64(time.Second))
}

func firstLine(candidates ...string) string {
	for _, s := range candidates {
		for _, l := range strings.Split(s, "\n") {
			if l = strings.TrimSpace(l); l != "" {
				if len(l) > 200 {
					l = l[:200]
				}
				return l
			}
		}
	}
	return ""
}

func rank(s string) int {
	switch s {
	case Failed:
		return 2
	case Passed:
		return 1
	}
	return 0
}

func worse(a, b Case) Case {
	took, file := a.Took+b.Took, a.File
	if b.Took > a.Took {
		file = b.File
	}
	if rank(b.Status) > rank(a.Status) {
		a = b
	}
	a.Took, a.File = took, file
	return a
}
