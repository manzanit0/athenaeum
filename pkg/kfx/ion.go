// Package kfx reads Amazon's KFX ebook container: the binary layout, the
// Amazon Ion values the fragments are written in and the symbol tables
// that name their fields.
//
// This file is the Ion decoder. It covers the binary encoding of Ion 1.0
// as the KFX fragments use it, and keeps symbols as numeric IDs: turning
// an ID into a name needs a SymbolTable.
package kfx

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"
	"unicode/utf8"
)

var (
	// ErrTruncated is returned when Ion data ends inside a value.
	ErrTruncated = errors.New("kfx: truncated Ion data")
	// ErrMalformed is returned when Ion data is not valid.
	ErrMalformed = errors.New("kfx: malformed Ion data")
)

// maxDepth bounds how deeply Ion values may nest.
const maxDepth = 64

// Kind is the Ion type of a Value.
type Kind uint8

// The Ion types.
const (
	KindNull Kind = iota
	KindBool
	KindInt
	KindFloat
	KindDecimal
	KindTimestamp
	KindSymbol
	KindString
	KindClob
	KindBlob
	KindList
	KindSExp
	KindStruct
)

// Field is a named value of a struct. Name is a symbol ID.
type Field struct {
	Name  uint64
	Value Value
}

// Value is one decoded Ion value. Only the members matching Kind are
// set. Blob, clob and timestamp bytes alias the decoded input.
type Value struct {
	// Kind is the Ion type.
	Kind Kind
	// IsNull is true for a null of any type.
	IsNull bool
	// Annotations lists the symbol IDs the value is annotated with.
	Annotations []uint64

	// Bool holds a KindBool value.
	Bool bool
	// Int holds a KindInt value that fits an int64; Big holds it otherwise.
	Int int64
	Big *big.Int
	// Float holds a KindFloat value.
	Float float64
	// Coef and Exp hold a KindDecimal value: Coef × 10^Exp.
	Coef *big.Int
	Exp  int64
	// Symbol holds the ID of a KindSymbol value.
	Symbol uint64
	// Text holds a KindString value.
	Text string
	// Bytes holds a KindBlob or KindClob value, or the raw encoding of
	// a KindTimestamp.
	Bytes []byte
	// Items holds the elements of a KindList or KindSExp.
	Items []Value
	// Fields holds the members of a KindStruct, in file order.
	Fields []Field
}

// Get returns the first field of a struct whose name is the symbol ID.
func (v Value) Get(name uint64) (Value, bool) {
	for _, f := range v.Fields {
		if f.Name == name {
			return f.Value, true
		}
	}
	return Value{}, false
}

// Uint returns an integer value that is not negative.
func (v Value) Uint() (uint64, bool) {
	if v.Kind != KindInt || v.IsNull || v.Big != nil || v.Int < 0 {
		return 0, false
	}
	return uint64(v.Int), true
}

// Annotated reports whether the value carries the annotation.
func (v Value) Annotated(id uint64) bool {
	for _, a := range v.Annotations {
		if a == id {
			return true
		}
	}
	return false
}

// Decode returns the first value in b, after the optional Ion version
// marker and any padding.
func Decode(b []byte) (Value, error) {
	all, err := DecodeAll(b)
	if err != nil {
		return Value{}, err
	}
	if len(all) == 0 {
		return Value{}, fmt.Errorf("%w: no value", ErrMalformed)
	}
	return all[0], nil
}

// DecodeAll returns every top level value in b. Version markers and
// padding are skipped.
func DecodeAll(b []byte) ([]Value, error) {
	d := &decoder{b: b}
	var out []Value
	for d.pos < len(d.b) {
		if d.b[d.pos] == 0xE0 {
			if len(d.b)-d.pos < 4 || d.b[d.pos+1] != 1 || d.b[d.pos+2] != 0 || d.b[d.pos+3] != 0xEA {
				return nil, fmt.Errorf("%w: bad version marker", ErrMalformed)
			}
			d.pos += 4
			continue
		}
		v, pad, err := d.value()
		if err != nil {
			return nil, err
		}
		if !pad {
			out = append(out, v)
		}
	}
	return out, nil
}

// hasVersionMarker reports whether b starts with the Ion 1.0 marker.
func hasVersionMarker(b []byte) bool {
	return len(b) >= 4 && b[0] == 0xE0 && b[1] == 1 && b[2] == 0 && b[3] == 0xEA
}

// valueKinds maps the Ion type codes that carry a length to their Kind.
var valueKinds = map[byte]Kind{
	2: KindInt, 3: KindInt, 5: KindDecimal, 6: KindTimestamp, 7: KindSymbol,
	8: KindString, 9: KindClob, 10: KindBlob, 11: KindList, 12: KindSExp, 13: KindStruct,
}

// decoder reads Ion values from b.
type decoder struct {
	b     []byte
	pos   int
	depth int
}

// take returns the next n bytes.
func (d *decoder) take(n int) ([]byte, error) {
	if n < 0 || n > len(d.b)-d.pos {
		return nil, ErrTruncated
	}
	out := d.b[d.pos : d.pos+n]
	d.pos += n
	return out, nil
}

// varUInt reads a variable length unsigned integer: seven bits per
// byte, the last byte flagged by its high bit.
func (d *decoder) varUInt() (uint64, error) {
	var n uint64
	for range 10 {
		if d.pos >= len(d.b) {
			return 0, ErrTruncated
		}
		c := d.b[d.pos]
		d.pos++
		if n>>57 != 0 {
			return 0, fmt.Errorf("%w: integer too large", ErrMalformed)
		}
		n = n<<7 | uint64(c&0x7f)
		if c&0x80 != 0 {
			return n, nil
		}
	}
	return 0, fmt.Errorf("%w: integer too long", ErrMalformed)
}

// varInt reads a variable length signed integer: like varUInt, with the
// sign in the second bit of the first byte.
func (d *decoder) varInt() (int64, error) {
	if d.pos >= len(d.b) {
		return 0, ErrTruncated
	}
	c := d.b[d.pos]
	d.pos++
	neg := c&0x40 != 0
	n := int64(c & 0x3f)
	for c&0x80 == 0 {
		if d.pos >= len(d.b) {
			return 0, ErrTruncated
		}
		c = d.b[d.pos]
		d.pos++
		if n>>55 != 0 {
			return 0, fmt.Errorf("%w: integer too large", ErrMalformed)
		}
		n = n<<7 | int64(c&0x7f)
	}
	if neg {
		n = -n
	}
	return n, nil
}

// length reads the length of a value from the low nibble of its type
// byte, which may be followed by a variable length integer.
func (d *decoder) length(l byte, extended bool) (int, error) {
	if !extended {
		return int(l), nil
	}
	n, err := d.varUInt()
	if err != nil {
		return 0, err
	}
	if n > uint64(len(d.b)) {
		return 0, ErrTruncated
	}
	return int(n), nil
}

// child returns a decoder over body, one level deeper.
func (d *decoder) child(body []byte) (*decoder, error) {
	if d.depth >= maxDepth {
		return nil, fmt.Errorf("%w: nested too deeply", ErrMalformed)
	}
	return &decoder{b: body, depth: d.depth + 1}, nil
}

// value reads one value. pad is true when it was padding.
func (d *decoder) value() (v Value, pad bool, err error) {
	if d.pos >= len(d.b) {
		return Value{}, false, ErrTruncated
	}
	td := d.b[d.pos]
	d.pos++
	t, l := td>>4, td&0x0f
	switch t {
	case 0:
		if l == 15 {
			return Value{Kind: KindNull, IsNull: true}, false, nil
		}
		n, err := d.length(l, l == 14)
		if err != nil {
			return Value{}, false, err
		}
		if _, err := d.take(n); err != nil {
			return Value{}, false, err
		}
		return Value{}, true, nil
	case 1:
		switch l {
		case 0, 1:
			return Value{Kind: KindBool, Bool: l == 1}, false, nil
		case 15:
			return Value{Kind: KindBool, IsNull: true}, false, nil
		}
		return Value{}, false, fmt.Errorf("%w: bad boolean", ErrMalformed)
	case 4:
		return d.float(l)
	case 14:
		return d.annotated(l)
	case 15:
		return Value{}, false, fmt.Errorf("%w: reserved type", ErrMalformed)
	}
	kind := valueKinds[t]
	if l == 15 {
		return Value{Kind: kind, IsNull: true}, false, nil
	}
	n, err := d.length(l, l == 14 || (t == 13 && l == 1))
	if err != nil {
		return Value{}, false, err
	}
	body, err := d.take(n)
	if err != nil {
		return Value{}, false, err
	}
	v, err = d.body(t, kind, body)
	return v, false, err
}

// float reads a float of the length coded in l.
func (d *decoder) float(l byte) (Value, bool, error) {
	switch l {
	case 15:
		return Value{Kind: KindFloat, IsNull: true}, false, nil
	case 0:
		return Value{Kind: KindFloat}, false, nil
	case 4, 8:
		body, err := d.take(int(l))
		if err != nil {
			return Value{}, false, err
		}
		var bits uint64
		for _, c := range body {
			bits = bits<<8 | uint64(c)
		}
		if l == 4 {
			return Value{Kind: KindFloat, Float: float64(math.Float32frombits(uint32(bits)))}, false, nil
		}
		return Value{Kind: KindFloat, Float: math.Float64frombits(bits)}, false, nil
	}
	return Value{}, false, fmt.Errorf("%w: bad float length", ErrMalformed)
}

// annotated reads an annotation wrapper whose length is coded in l.
func (d *decoder) annotated(l byte) (Value, bool, error) {
	if l < 3 || l == 15 {
		return Value{}, false, fmt.Errorf("%w: bad annotation length", ErrMalformed)
	}
	n, err := d.length(l, l == 14)
	if err != nil {
		return Value{}, false, err
	}
	body, err := d.take(n)
	if err != nil {
		return Value{}, false, err
	}
	c, err := d.child(body)
	if err != nil {
		return Value{}, false, err
	}
	alen, err := c.varUInt()
	if err != nil {
		return Value{}, false, err
	}
	raw, err := c.take(int(min(alen, uint64(len(body)))))
	if err != nil || uint64(len(raw)) != alen {
		return Value{}, false, ErrTruncated
	}
	ids := &decoder{b: raw}
	var annots []uint64
	for ids.pos < len(ids.b) {
		id, err := ids.varUInt()
		if err != nil {
			return Value{}, false, err
		}
		annots = append(annots, id)
	}
	v, pad, err := c.value()
	if err != nil {
		return Value{}, false, err
	}
	if pad || c.pos != len(c.b) || len(annots) == 0 {
		return Value{}, false, fmt.Errorf("%w: bad annotation", ErrMalformed)
	}
	v.Annotations = annots
	return v, false, nil
}

// body decodes the content of a value of Ion type t.
func (d *decoder) body(t byte, kind Kind, body []byte) (Value, error) {
	switch t {
	case 2, 3:
		return intValue(t == 3, body), nil
	case 5:
		return decimalValue(body)
	case 6:
		return Value{Kind: kind, Bytes: body}, nil
	case 7:
		if len(body) > 8 {
			return Value{}, fmt.Errorf("%w: symbol ID too large", ErrMalformed)
		}
		var id uint64
		for _, c := range body {
			id = id<<8 | uint64(c)
		}
		return Value{Kind: kind, Symbol: id}, nil
	case 8:
		if !utf8.Valid(body) {
			return Value{}, fmt.Errorf("%w: string is not UTF-8", ErrMalformed)
		}
		return Value{Kind: kind, Text: string(body)}, nil
	case 9, 10:
		return Value{Kind: kind, Bytes: body}, nil
	}
	c, err := d.child(body)
	if err != nil {
		return Value{}, err
	}
	if t == 13 {
		return c.structure()
	}
	v := Value{Kind: kind}
	for c.pos < len(c.b) {
		item, pad, err := c.value()
		if err != nil {
			return Value{}, err
		}
		if !pad {
			v.Items = append(v.Items, item)
		}
	}
	return v, nil
}

// structure reads the fields of a struct from the rest of c.
func (c *decoder) structure() (Value, error) {
	v := Value{Kind: KindStruct}
	for c.pos < len(c.b) {
		name, err := c.varUInt()
		if err != nil {
			return Value{}, err
		}
		item, pad, err := c.value()
		if err != nil {
			return Value{}, err
		}
		if !pad {
			v.Fields = append(v.Fields, Field{Name: name, Value: item})
		}
	}
	return v, nil
}

// intValue decodes the magnitude of an integer.
func intValue(negative bool, body []byte) Value {
	if len(body) <= 8 {
		var u uint64
		for _, c := range body {
			u = u<<8 | uint64(c)
		}
		switch {
		case !negative && u <= math.MaxInt64:
			return Value{Kind: KindInt, Int: int64(u)}
		case negative && u <= 1<<63:
			return Value{Kind: KindInt, Int: -int64(u)}
		}
	}
	b := new(big.Int).SetBytes(body)
	if negative {
		b.Neg(b)
	}
	return Value{Kind: KindInt, Big: b}
}

// decimalValue decodes an exponent followed by a signed coefficient.
func decimalValue(body []byte) (Value, error) {
	v := Value{Kind: KindDecimal, Coef: new(big.Int)}
	if len(body) == 0 {
		return v, nil
	}
	d := &decoder{b: body}
	exp, err := d.varInt()
	if err != nil {
		return Value{}, err
	}
	v.Exp = exp
	rest := body[d.pos:]
	if len(rest) == 0 {
		return v, nil
	}
	mag := append([]byte(nil), rest...)
	negative := mag[0]&0x80 != 0
	mag[0] &= 0x7f
	v.Coef.SetBytes(mag)
	if negative {
		v.Coef.Neg(v.Coef)
	}
	return v, nil
}

// Format renders the value on one line, naming symbols with t. A nil
// table names every symbol by its ID.
func (v Value) Format(t *SymbolTable) string {
	var sb strings.Builder
	v.format(&sb, t)
	return sb.String()
}

// maxShown bounds how much text or binary is shown by Format.
const maxShown = 60

func (v Value) format(sb *strings.Builder, t *SymbolTable) {
	for _, a := range v.Annotations {
		sb.WriteString(symbolName(t, a))
		sb.WriteString("::")
	}
	if v.IsNull {
		sb.WriteString("null")
		return
	}
	switch v.Kind {
	case KindBool:
		sb.WriteString(strconv.FormatBool(v.Bool))
	case KindInt:
		if v.Big != nil {
			sb.WriteString(v.Big.String())
		} else {
			sb.WriteString(strconv.FormatInt(v.Int, 10))
		}
	case KindFloat:
		sb.WriteString(strconv.FormatFloat(v.Float, 'g', -1, 64))
	case KindDecimal:
		fmt.Fprintf(sb, "%sd%d", v.Coef, v.Exp)
	case KindTimestamp:
		fmt.Fprintf(sb, "timestamp(%x)", v.Bytes)
	case KindSymbol:
		sb.WriteString("'" + symbolName(t, v.Symbol) + "'")
	case KindString:
		text := v.Text
		if len(text) > maxShown {
			text = text[:maxShown] + "…"
		}
		sb.WriteString(strconv.Quote(text))
	case KindClob, KindBlob:
		fmt.Fprintf(sb, "blob(%d bytes)", len(v.Bytes))
	case KindList, KindSExp:
		open, closing := "[", "]"
		if v.Kind == KindSExp {
			open, closing = "(", ")"
		}
		sb.WriteString(open)
		for i, item := range v.Items {
			if i > 0 {
				sb.WriteString(", ")
			}
			item.format(sb, t)
		}
		sb.WriteString(closing)
	case KindStruct:
		sb.WriteString("{")
		for i, f := range v.Fields {
			if i > 0 {
				sb.WriteString(", ")
			}
			sb.WriteString(symbolName(t, f.Name) + ": ")
			f.Value.format(sb, t)
		}
		sb.WriteString("}")
	default:
		sb.WriteString("null")
	}
}
