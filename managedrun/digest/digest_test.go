package digest

import (
	"encoding/json"
	"errors"
	"math"
	"testing"
)

func TestCanonicalizeRFC8785Examples(t *testing.T) {
	// RFC 8785 section 3.2.3 input and output.
	// esc builds a JSON \uXXXX escape at run time so that the escape text
	// itself never appears in this source file.
	esc := func(hex string) string { return "\\" + "u" + hex }
	in := `{
  "numbers": [333333333.33333329, 1E30, 4.50, 2e-3, 0.000000000000000000000000001],
  "string": "` + esc("20ac") + `$` + esc("000F") + esc("000a") + `A'` + esc("0042") + esc("0022") + esc("005c") + `\\\"\/",
  "literals": [null, true, false]
}`
	want := `{"literals":[null,true,false],"numbers":[333333333.3333333,1e+30,4.5,0.002,1e-27],"string":"` +
		"€" + `$` + esc("000f") + `\nA'B\"\\\\\"/"}`
	got, err := Canonicalize(json.RawMessage(in))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}

func TestNumberFormatting(t *testing.T) {
	// RFC 8785 appendix B samples (IEEE 754 bit patterns).
	cases := []struct {
		bits uint64
		want string
	}{
		{0x0000000000000000, "0"},
		{0x8000000000000000, "0"},
		{0x0000000000000001, "5e-324"},
		{0x8000000000000001, "-5e-324"},
		{0x7fefffffffffffff, "1.7976931348623157e+308"},
		{0xffefffffffffffff, "-1.7976931348623157e+308"},
		{0x4340000000000000, "9007199254740992"},
		{0xc340000000000000, "-9007199254740992"},
		{0x4430000000000000, "295147905179352830000"},
		{0x44b52d02c7e14af5, "9.999999999999997e+22"},
		{0x44b52d02c7e14af6, "1e+23"},
		{0x44b52d02c7e14af7, "1.0000000000000001e+23"},
		{0x444b1ae4d6e2ef4e, "999999999999999700000"},
		{0x444b1ae4d6e2ef4f, "999999999999999900000"},
		{0x444b1ae4d6e2ef50, "1e+21"},
		{0x3eb0c6f7a0b5ed8c, "9.999999999999997e-7"},
		{0x3eb0c6f7a0b5ed8d, "0.000001"},
		{0x41b3de4355555553, "333333333.3333332"},
		{0x41b3de4355555554, "333333333.33333325"},
		{0x41b3de4355555555, "333333333.3333333"},
		{0x41b3de4355555556, "333333333.3333334"},
		{0x41b3de4355555557, "333333333.33333343"},
		{0xbecbf647612f3696, "-0.0000033333333333333333"},
		{0x43143ff3c1cb0959, "1424953923781206.2"},
	}
	for _, c := range cases {
		f := math.Float64frombits(c.bits)
		if got := FormatNumber(f); got != c.want {
			t.Errorf("%#016x: got %s want %s", c.bits, got, c.want)
		}
	}
}

func TestKeyOrderUTF16(t *testing.T) {
	// RFC 8785 section 3.2.3 sorting example: UTF-16 order differs from
	// code point order for the emoji (surrogate pair) versus U+FB33.
	in := `{"€":"Euro Sign","\r":"Carriage Return","דּ":"Hebrew Letter Dalet With Dagesh","1":"One","😀":"Emoji: Grinning Face","\u0080":"Control","ö":"Latin Small Letter O With Diaeresis"}`
	got, err := Canonicalize(json.RawMessage(in))
	if err != nil {
		t.Fatal(err)
	}
	var order []string
	dec := json.NewDecoder(bytesReader(got))
	if _, err := dec.Token(); err != nil {
		t.Fatal(err)
	}
	for dec.More() {
		k, err := dec.Token()
		if err != nil {
			t.Fatal(err)
		}
		order = append(order, k.(string))
		var v any
		if err := dec.Decode(&v); err != nil {
			t.Fatal(err)
		}
	}
	want := []string{"\r", "1", "\u0080", "ö", "€", "\U0001F600", "דּ"}
	if len(order) != len(want) {
		t.Fatalf("got %q", order)
	}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("position %d: got %q want %q (all %q)", i, order[i], want[i], order)
		}
	}
}

func TestOfStableAcrossKeyOrder(t *testing.T) {
	a, err := Of(json.RawMessage(`{"b":[1,2,{"y":true,"x":null}],"a":"z"}`))
	if err != nil {
		t.Fatal(err)
	}
	b, err := Of(json.RawMessage("{ \"a\" : \"z\",\n \"b\": [1.0, 2e0, {\"x\":null, \"y\":true}] }"))
	if err != nil {
		t.Fatal(err)
	}
	if a != b {
		t.Fatalf("digests differ: %s vs %s", a, b)
	}
	if !a.Valid() {
		t.Fatalf("invalid digest %q", a)
	}
	type s struct {
		A string `json:"a"`
		B int    `json:"b"`
	}
	c, err := Of(s{A: "x", B: 1})
	if err != nil {
		t.Fatal(err)
	}
	d, err := Of(json.RawMessage(`{"b":1,"a":"x"}`))
	if err != nil {
		t.Fatal(err)
	}
	if c != d {
		t.Fatalf("struct and raw differ: %s vs %s", c, d)
	}
}

func TestCanonicalizeErrors(t *testing.T) {
	if _, err := Canonicalize(json.RawMessage([]byte{'"', 0xff, '"'})); !errors.Is(err, ErrInvalidUTF8) {
		t.Fatalf("want ErrInvalidUTF8, got %v", err)
	}
	if _, err := Canonicalize(json.RawMessage(`1e400`)); !errors.Is(err, ErrNonFinite) {
		t.Fatalf("want ErrNonFinite, got %v", err)
	}
	if _, err := Canonicalize(json.RawMessage(`{} {}`)); !errors.Is(err, ErrInvalidJSON) {
		t.Fatalf("want ErrInvalidJSON, got %v", err)
	}
	if Digest("sha256:abc").Valid() {
		t.Fatal("short digest must be invalid")
	}
}
