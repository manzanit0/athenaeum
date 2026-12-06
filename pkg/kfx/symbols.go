package kfx

import (
	"fmt"
	"slices"
)

// YJSymbols is the name of the shared symbol table Amazon's tools
// import to name the fields and fragment types of KFX.
const YJSymbols = "YJ_symbols"

// The symbol IDs Ion reserves for its own use, which a symbol table
// struct is written with.
const (
	symSymbolTable uint64 = 3
	symName        uint64 = 4
	symVersion     uint64 = 5
	symImports     uint64 = 6
	symSymbols     uint64 = 7
	symMaxID       uint64 = 8
)

// systemSymbols are the Ion symbols 1 to 9.
var systemSymbols = []string{
	"$ion", "$ion_1_0", "$ion_symbol_table", "name", "version",
	"imports", "symbols", "max_id", "$ion_shared_symbol_table",
}

// Import is a shared symbol table a document refers to.
type Import struct {
	// Name and Version identify the shared table.
	Name    string
	Version int
	// MaxID is how many symbol IDs the import takes, whether or not its
	// names are known.
	MaxID int
	// Symbols holds the names of the shared table when they are known;
	// Symbols[0] is the first ID of the import.
	Symbols []string
}

// SymbolTable maps symbol IDs to names: the Ion system symbols first,
// then the imports in order, then the symbols local to the document.
type SymbolTable struct {
	// Imports lists the shared tables the document imports.
	Imports []Import
	// Local lists the document's own symbols, numbered after the imports.
	Local []string
}

// Name returns the name of the symbol ID. It reports false when the ID
// is not in the table, or belongs to an import whose names are unknown.
func (t *SymbolTable) Name(id uint64) (string, bool) {
	if id == 0 {
		return "", false
	}
	if id <= uint64(len(systemSymbols)) {
		return systemSymbols[id-1], true
	}
	if t == nil {
		return "", false
	}
	n := id - uint64(len(systemSymbols)) - 1
	for _, imp := range t.Imports {
		if n < uint64(imp.MaxID) {
			if n < uint64(len(imp.Symbols)) {
				return imp.Symbols[n], true
			}
			return "", false
		}
		n -= uint64(imp.MaxID)
	}
	if n < uint64(len(t.Local)) {
		return t.Local[n], true
	}
	return "", false
}

// ID returns the symbol ID of name.
func (t *SymbolTable) ID(name string) (uint64, bool) {
	if i := slices.Index(systemSymbols, name); i >= 0 {
		return uint64(i) + 1, true
	}
	if t == nil {
		return 0, false
	}
	offset := uint64(len(systemSymbols)) + 1
	for _, imp := range t.Imports {
		if i := slices.Index(imp.Symbols, name); i >= 0 && i < imp.MaxID {
			return offset + uint64(i), true
		}
		offset += uint64(imp.MaxID)
	}
	if i := slices.Index(t.Local, name); i >= 0 {
		return offset + uint64(i), true
	}
	return 0, false
}

// symbolName returns the name of id in t, or "$id" when it has none.
func symbolName(t *SymbolTable, id uint64) string {
	if name, ok := t.Name(id); ok && name != "" {
		return name
	}
	return fmt.Sprintf("$%d", id)
}

// ParseSymbolTable reads the struct of a local symbol table, the value
// annotated $ion_symbol_table that opens a KFX document's symbols.
// shared supplies the names of the shared tables it imports, by name.
func ParseSymbolTable(v Value, shared map[string][]string) (*SymbolTable, error) {
	if v.Kind != KindStruct || v.IsNull || !v.Annotated(symSymbolTable) {
		return nil, fmt.Errorf("kfx: not a symbol table")
	}
	t := &SymbolTable{}
	if list, ok := v.Get(symImports); ok && list.Kind == KindList {
		for _, item := range list.Items {
			imp, err := parseImport(item, shared)
			if err != nil {
				return nil, err
			}
			t.Imports = append(t.Imports, imp)
		}
	}
	if list, ok := v.Get(symSymbols); ok && list.Kind == KindList {
		for _, item := range list.Items {
			t.Local = append(t.Local, item.Text)
		}
	}
	return t, nil
}

// parseImport reads one entry of the imports of a symbol table.
func parseImport(v Value, shared map[string][]string) (Import, error) {
	if v.Kind != KindStruct {
		return Import{}, fmt.Errorf("kfx: bad symbol table import")
	}
	var imp Import
	if name, ok := v.Get(symName); ok {
		imp.Name = name.Text
	}
	if version, ok := v.Get(symVersion); ok {
		if n, ok := version.Uint(); ok {
			imp.Version = int(n)
		}
	}
	imp.Symbols = shared[imp.Name]
	imp.MaxID = len(imp.Symbols)
	if max, ok := v.Get(symMaxID); ok {
		n, ok := max.Uint()
		if !ok || n > 1<<24 {
			return Import{}, fmt.Errorf("kfx: bad symbol table max_id")
		}
		imp.MaxID = int(n)
	}
	return imp, nil
}
