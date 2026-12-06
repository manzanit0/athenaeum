package kfx

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"testing"
)

// The helpers below write Ion, so the tests build their own containers.

func varUInt(n uint64) []byte {
	var b []byte
	for {
		b = append([]byte{byte(n & 0x7f)}, b...)
		n >>= 7
		if n == 0 {
			break
		}
	}
	b[len(b)-1] |= 0x80
	return b
}

func tlv(t byte, body []byte) []byte {
	if len(body) < 14 {
		return append([]byte{t<<4 | byte(len(body))}, body...)
	}
	out := append([]byte{t<<4 | 14}, varUInt(uint64(len(body)))...)
	return append(out, body...)
}

func uintBytes(n uint64) []byte {
	var b []byte
	for ; n > 0; n >>= 8 {
		b = append([]byte{byte(n)}, b...)
	}
	return b
}

func encInt(n uint64) []byte         { return tlv(2, uintBytes(n)) }
func encSym(id uint64) []byte        { return tlv(7, uintBytes(id)) }
func encStr(s string) []byte         { return tlv(8, []byte(s)) }
func encList(items ...[]byte) []byte { return tlv(11, bytes.Join(items, nil)) }

type kv struct {
	name  uint64
	value []byte
}

func encStruct(fields ...kv) []byte {
	var body []byte
	for _, f := range fields {
		body = append(body, varUInt(f.name)...)
		body = append(body, f.value...)
	}
	return tlv(13, body)
}

func encAnnot(value []byte, ids ...uint64) []byte {
	var a []byte
	for _, id := range ids {
		a = append(a, varUInt(id)...)
	}
	return tlv(14, append(append(varUInt(uint64(len(a))), a...), value...))
}

var bvm = []byte{0xE0, 0x01, 0x00, 0xEA}

func TestDecodeScalars(t *testing.T) {
	f64 := make([]byte, 9)
	f64[0] = 0x48
	binary.BigEndian.PutUint64(f64[1:], math.Float64bits(1.5))

	tests := []struct {
		name  string
		in    []byte
		check func(Value) bool
	}{
		{"positive int", []byte{0x21, 0xFF}, func(v Value) bool { return v.Kind == KindInt && v.Int == 255 }},
		{"negative int", []byte{0x31, 0x05}, func(v Value) bool { return v.Int == -5 }},
		{"zero", []byte{0x20}, func(v Value) bool { return v.Kind == KindInt && v.Int == 0 }},
		{"min int64", []byte{0x38, 0x80, 0, 0, 0, 0, 0, 0, 0}, func(v Value) bool { return v.Big == nil && v.Int == math.MinInt64 }},
		{"big int", append([]byte{0x29, 0x01}, make([]byte, 8)...), func(v Value) bool { return v.Big != nil && v.Big.BitLen() == 65 }},
		{"true", []byte{0x11}, func(v Value) bool { return v.Kind == KindBool && v.Bool }},
		{"typed null", []byte{0x8F}, func(v Value) bool { return v.Kind == KindString && v.IsNull }},
		{"float64", f64, func(v Value) bool { return v.Float == 1.5 }},
		{"decimal", []byte{0x52, 0xC1, 0x0F}, func(v Value) bool { return v.Coef.Int64() == 15 && v.Exp == -1 }},
		{"negative decimal", []byte{0x52, 0x80, 0x8F}, func(v Value) bool { return v.Coef.Int64() == -15 && v.Exp == 0 }},
		{"symbol", []byte{0x72, 0x01, 0x02}, func(v Value) bool { return v.Symbol == 0x102 }},
		{"string", encStr("héllo"), func(v Value) bool { return v.Text == "héllo" }},
		{"long string", encStr("0123456789abcdef"), func(v Value) bool { return v.Text == "0123456789abcdef" }},
		{"padding first", []byte{0x01, 0xAA, 0x21, 0x07}, func(v Value) bool { return v.Int == 7 }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v, err := Decode(tt.in)
			if err != nil {
				t.Fatal(err)
			}
			if !tt.check(v) {
				t.Errorf("decoded %#v", v)
			}
		})
	}
}

func TestDecodeStructure(t *testing.T) {
	in := encAnnot(encStruct(
		kv{10, encList(encInt(1), encStr("two"))},
		kv{11, encStruct(kv{12, []byte{0x10}})},
	), 20, 21)
	v, err := Decode(append(bvm, in...))
	if err != nil {
		t.Fatal(err)
	}
	if !v.Annotated(20) || !v.Annotated(21) || v.Annotated(22) {
		t.Errorf("annotations %v", v.Annotations)
	}
	list, _ := v.Get(10)
	if len(list.Items) != 2 || list.Items[1].Text != "two" {
		t.Errorf("list %#v", list)
	}
	inner, _ := v.Get(11)
	if f, _ := inner.Get(12); f.Kind != KindBool || f.Bool {
		t.Errorf("inner %#v", inner)
	}
	if got, want := v.Format(nil), `$20::$21::{$10: [1, "two"], $11: {$12: false}}`; got != want {
		t.Errorf("Format = %s, want %s", got, want)
	}
}

func TestDecodeErrors(t *testing.T) {
	deep := []byte{0x20}
	for range maxDepth + 2 {
		deep = tlv(11, deep)
	}
	tests := []struct {
		name string
		in   []byte
		want error
	}{
		{"truncated string", []byte{0x85, 'a'}, ErrTruncated},
		{"truncated length", []byte{0x8E}, ErrTruncated},
		{"empty", nil, ErrMalformed},
		{"bad marker", []byte{0xE0, 0x02, 0x00, 0xEA}, ErrMalformed},
		{"reserved type", []byte{0xF0}, ErrMalformed},
		{"bad bool", []byte{0x13}, ErrMalformed},
		{"bad annotation length", []byte{0xE1, 0x81}, ErrMalformed},
		{"too deep", deep, ErrMalformed},
		{"length beyond data", []byte{0x8E, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF}, ErrTruncated},
		{"string not UTF-8", []byte{0x81, 0xFF}, ErrMalformed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := Decode(tt.in); !errors.Is(err, tt.want) {
				t.Errorf("error = %v, want %v", err, tt.want)
			}
		})
	}
}

var testYJ = []string{
	"bcIndexTabOffset", "bcIndexTabLength", "bcDocSymbolOffset", "bcDocSymbolLength",
	"book_navigation", "title_text",
}

// yjID returns the symbol ID of a name of testYJ.
func yjID(name string) uint64 {
	for i, n := range testYJ {
		if n == name {
			return uint64(len(systemSymbols)) + 1 + uint64(i)
		}
	}
	panic(name)
}

// buildContainer writes a container with an Ion entity and a media entity.
func buildContainer(t *testing.T) []byte {
	t.Helper()
	local := yjID("title_text") + 1 // the first local symbol
	frag := append(append([]byte{}, bvm...), encAnnot(encStruct(
		kv{yjID("title_text"), encStr("Hello")},
		kv{local, encSym(local + 1)},
	), yjID("book_navigation"))...)
	entity1 := append([]byte("ENTY\x01\x00\x0a\x00\x00\x00"), frag...)
	entity2 := []byte("\xff\xd8\xff\xe0 not Ion")

	docSyms := append(append([]byte{}, bvm...), encAnnot(encStruct(
		kv{symImports, encList(encStruct(
			kv{symName, encStr(YJSymbols)}, kv{symVersion, encInt(10)}, kv{symMaxID, encInt(uint64(len(testYJ)))},
		))},
		kv{symSymbols, encList(encStr("local_a"), encStr("local_b"))},
	), symSymbolTable)...)

	var entities []byte
	index := make([]byte, 2*indexEntrySize)
	put := func(i int, id, typ uint32, payload []byte) {
		e := index[i*indexEntrySize:]
		binary.LittleEndian.PutUint32(e, id)
		binary.LittleEndian.PutUint32(e[4:], typ)
		binary.LittleEndian.PutUint64(e[8:], uint64(len(entities)))
		binary.LittleEndian.PutUint64(e[16:], uint64(len(payload)))
		entities = append(entities, payload...)
	}
	put(0, 500, uint32(yjID("book_navigation")), entity1)
	put(1, 501, 417, entity2)

	indexOffset := uint64(headerSize + len(entities))
	docOffset := indexOffset + uint64(len(index))
	infoOffset := docOffset + uint64(len(docSyms))
	info := append(append([]byte{}, bvm...), encStruct(
		kv{yjID("bcIndexTabOffset"), encInt(indexOffset)},
		kv{yjID("bcIndexTabLength"), encInt(uint64(len(index)))},
		kv{yjID("bcDocSymbolOffset"), encInt(docOffset)},
		kv{yjID("bcDocSymbolLength"), encInt(uint64(len(docSyms)))},
	)...)

	header := make([]byte, headerSize)
	copy(header, "CONT")
	binary.LittleEndian.PutUint16(header[4:], 2)
	binary.LittleEndian.PutUint32(header[6:], headerSize)
	binary.LittleEndian.PutUint32(header[10:], uint32(infoOffset))
	binary.LittleEndian.PutUint32(header[14:], uint32(len(info)))

	var out []byte
	for _, part := range [][]byte{header, entities, index, docSyms, info} {
		out = append(out, part...)
	}
	return out
}

func TestOpen(t *testing.T) {
	c, err := Open(buildContainer(t), Options{YJSymbols: testYJ})
	if err != nil {
		t.Fatal(err)
	}
	if c.Version != 2 || len(c.Entities) != 2 {
		t.Fatalf("version %d, %d entities", c.Version, len(c.Entities))
	}
	first := yjID("title_text") + 1
	if got := c.Name(first); got != "local_a" {
		t.Errorf("first local symbol = %q", got)
	}

	nav := c.Entities[0]
	if nav.ID != 500 || c.Name(uint64(nav.Type)) != "book_navigation" || !nav.IsIon() {
		t.Errorf("entity %+v", nav)
	}
	v, err := nav.Value()
	if err != nil {
		t.Fatal(err)
	}
	if got, want := v.Format(c.Symbols), `book_navigation::{title_text: "Hello", local_a: 'local_b'}`; got != want {
		t.Errorf("Format = %s, want %s", got, want)
	}

	media := c.Entities[1]
	if media.IsIon() || !bytes.HasPrefix(media.Data, []byte{0xff, 0xd8}) {
		t.Errorf("media entity %+v", media)
	}
	if _, err := media.Value(); !errors.Is(err, ErrMalformed) {
		t.Errorf("media Value error = %v", err)
	}
}

func TestOpenRejects(t *testing.T) {
	good := buildContainer(t)
	opts := Options{YJSymbols: testYJ}
	truncated := good[:len(good)-10]
	badIndex := append([]byte(nil), good...)
	binary.LittleEndian.PutUint32(badIndex[14:], 4) // info shorter than its struct

	tests := []struct {
		name string
		data []byte
		opts Options
		want error
	}{
		{"empty", nil, opts, ErrNotKFX},
		{"other file", []byte("%PDF-1.7 and some more bytes"), opts, ErrNotKFX},
		{"drm", append([]byte("\xeaDRMION\xee"), make([]byte, 40)...), opts, ErrDRM},
		{"zip", append([]byte("PK\x03\x04"), make([]byte, 40)...), opts, ErrZip},
		{"truncated", truncated, opts, ErrTruncated},
		{"info without a value", badIndex, opts, ErrMalformed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := Open(tt.data, tt.opts); !errors.Is(err, tt.want) {
				t.Errorf("error = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestSymbolTable(t *testing.T) {
	st := &SymbolTable{
		Imports: []Import{{Name: "A", MaxID: 3, Symbols: []string{"a1", "a2"}}, {Name: "B", MaxID: 1, Symbols: []string{"b1"}}},
		Local:   []string{"l1"},
	}
	// 1-9 are Ion's, A takes 10-12, B takes 13 and the local symbols follow.
	for id, want := range map[uint64]string{4: "name", 10: "a1", 11: "a2", 13: "b1", 14: "l1"} {
		if got, ok := st.Name(id); !ok || got != want {
			t.Errorf("Name(%d) = %q, %v; want %q", id, got, ok, want)
		}
	}
	for _, id := range []uint64{0, 12, 15, 99} {
		if got, ok := st.Name(id); ok {
			t.Errorf("Name(%d) = %q, want none", id, got)
		}
	}
	if id, ok := st.ID("l1"); !ok || id != 14 {
		t.Errorf("ID(l1) = %d, %v", id, ok)
	}
	if got := symbolName(st, 12); got != "$12" {
		t.Errorf("symbolName of an unknown ID = %q", got)
	}
}

func TestBuiltInSymbols(t *testing.T) {
	if len(yjSymbols) != 842 || yjSymbols[0] != "language" || yjSymbols[len(yjSymbols)-1] != "vertex_list" {
		t.Fatalf("%d names, from %q to %q", len(yjSymbols), yjSymbols[0], yjSymbols[len(yjSymbols)-1])
	}
	st := &SymbolTable{Imports: []Import{{Name: YJSymbols, MaxID: len(yjSymbols), Symbols: yjSymbols}}}
	for _, name := range []string{infoIndexOffset, infoIndexLength, infoDocSymbolOffset, infoDocSymbolLength} {
		if _, ok := st.ID(name); !ok {
			t.Errorf("%s is not in the built in table", name)
		}
	}
	seen := map[string]bool{}
	for _, name := range yjSymbols {
		if seen[name] {
			t.Errorf("%s is listed twice", name)
		}
		seen[name] = true
	}
}
