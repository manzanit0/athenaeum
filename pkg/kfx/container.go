package kfx

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
)

var (
	// ErrNotKFX is returned for data that is not a KFX container.
	ErrNotKFX = errors.New("kfx: not a KFX container")
	// ErrDRM is returned for a book protected with DRM, which is not read.
	ErrDRM = errors.New("kfx: the book is protected with DRM")
	// ErrZip is returned for a KFX-ZIP archive, which has to be unpacked
	// to its container first.
	ErrZip = errors.New("kfx: KFX-ZIP archives are not supported yet")
)

// Layout of the container.
const (
	headerSize     = 18
	indexEntrySize = 24
	entityHeader   = 10
)

var (
	containerMagic = []byte("CONT")
	entityMagic    = []byte("ENTY")
	drmMagic       = []byte("\xeaDRMION\xee")
	zipMagic       = []byte("PK\x03\x04")
)

// Names of the fields of the container info.
const (
	infoIndexOffset     = "bcIndexTabOffset"
	infoIndexLength     = "bcIndexTabLength"
	infoDocSymbolOffset = "bcDocSymbolOffset"
	infoDocSymbolLength = "bcDocSymbolLength"
)

// Options configure Open.
type Options struct {
	// YJSymbols lists the names of the YJ_symbols shared table, in
	// order, the first one having the first ID after Ion's own symbols.
	// The default is the table built in, which a book made with a newer
	// version of the table may outgrow.
	YJSymbols []string
}

// Entity is one fragment of the container.
type Entity struct {
	// ID is the symbol ID naming the fragment.
	ID uint32
	// Type is the symbol ID of the kind of fragment.
	Type uint32
	// Data is the payload: Ion for most fragments, raw bytes for media.
	Data []byte
}

// IsIon reports whether the payload is Ion.
func (e Entity) IsIon() bool {
	return hasVersionMarker(e.Data)
}

// Value decodes the Ion value of the payload.
func (e Entity) Value() (Value, error) {
	if !e.IsIon() {
		return Value{}, fmt.Errorf("%w: payload is not Ion", ErrMalformed)
	}
	return Decode(e.Data)
}

// Container is an opened KFX container.
type Container struct {
	// Version is the container format version.
	Version uint16
	// Info is the struct describing where the parts of the container
	// are.
	Info Value
	// Symbols names the symbol IDs of the entities.
	Symbols *SymbolTable
	// Entities lists the fragments in the order of the index.
	Entities []Entity
}

// Open reads the KFX container in data, which it keeps referring to.
func Open(data []byte, opts Options) (*Container, error) {
	switch {
	case bytes.HasPrefix(data, drmMagic):
		return nil, ErrDRM
	case bytes.HasPrefix(data, zipMagic):
		return nil, ErrZip
	case len(data) < headerSize || !bytes.HasPrefix(data, containerMagic):
		return nil, ErrNotKFX
	}
	if len(opts.YJSymbols) == 0 {
		opts.YJSymbols = yjSymbols
	}
	c := &Container{Version: binary.LittleEndian.Uint16(data[4:])}
	headerLen := uint64(binary.LittleEndian.Uint32(data[6:]))
	infoPart, err := slice(data, uint64(binary.LittleEndian.Uint32(data[10:])), uint64(binary.LittleEndian.Uint32(data[14:])))
	if err != nil {
		return nil, fmt.Errorf("kfx: container info: %w", err)
	}
	shared := map[string][]string{YJSymbols: opts.YJSymbols}
	c.Symbols = &SymbolTable{Imports: []Import{{Name: YJSymbols, MaxID: len(opts.YJSymbols), Symbols: opts.YJSymbols}}}
	if c.Info, err = Decode(infoPart); err != nil {
		return nil, fmt.Errorf("kfx: container info: %w", err)
	}
	if c.Info.Kind != KindStruct {
		return nil, fmt.Errorf("kfx: container info is not a struct")
	}
	indexOffset, err := c.infoNumber(infoIndexOffset)
	if err != nil {
		return nil, err
	}
	indexLength, err := c.infoNumber(infoIndexLength)
	if err != nil {
		return nil, err
	}
	if docLength, _ := c.infoNumber(infoDocSymbolLength); docLength > 0 {
		docOffset, err := c.infoNumber(infoDocSymbolOffset)
		if err != nil {
			return nil, err
		}
		part, err := slice(data, docOffset, docLength)
		if err != nil {
			return nil, fmt.Errorf("kfx: document symbols: %w", err)
		}
		doc, err := Decode(part)
		if err != nil {
			return nil, fmt.Errorf("kfx: document symbols: %w", err)
		}
		if c.Symbols, err = ParseSymbolTable(doc, shared); err != nil {
			return nil, err
		}
	}
	index, err := slice(data, indexOffset, indexLength)
	if err != nil {
		return nil, fmt.Errorf("kfx: entity index: %w", err)
	}
	if len(index)%indexEntrySize != 0 {
		return nil, fmt.Errorf("kfx: entity index is not a whole number of entries")
	}
	for entry := index; len(entry) > 0; entry = entry[indexEntrySize:] {
		payload, err := slice(data, headerLen+binary.LittleEndian.Uint64(entry[8:]), binary.LittleEndian.Uint64(entry[16:]))
		if err != nil {
			return nil, fmt.Errorf("kfx: entity: %w", err)
		}
		if payload, err = entityPayload(payload); err != nil {
			return nil, err
		}
		c.Entities = append(c.Entities, Entity{
			ID:   binary.LittleEndian.Uint32(entry),
			Type: binary.LittleEndian.Uint32(entry[4:]),
			Data: payload,
		})
	}
	return c, nil
}

// Name returns the name of the symbol ID, or "$id" when it has none.
func (c *Container) Name(id uint64) string {
	return symbolName(c.Symbols, id)
}

// infoNumber returns the number in the container info field called name.
func (c *Container) infoNumber(name string) (uint64, error) {
	id, ok := c.Symbols.ID(name)
	if !ok {
		return 0, fmt.Errorf("kfx: %s is not in the YJ_symbols table", name)
	}
	v, ok := c.Info.Get(id)
	if !ok {
		return 0, fmt.Errorf("kfx: container info has no %s", name)
	}
	n, ok := v.Uint()
	if !ok {
		return 0, fmt.Errorf("kfx: container info %s is not a number", name)
	}
	return n, nil
}

// slice returns the length bytes of data from offset.
func slice(data []byte, offset, length uint64) ([]byte, error) {
	size := uint64(len(data))
	if offset > size || length > size-offset {
		return nil, ErrTruncated
	}
	return data[offset : offset+length], nil
}

// entityPayload strips the header from an entity, when it has one.
func entityPayload(b []byte) ([]byte, error) {
	if len(b) < entityHeader || !bytes.HasPrefix(b, entityMagic) {
		return b, nil
	}
	n := uint64(binary.LittleEndian.Uint32(b[6:]))
	if n < entityHeader || n > uint64(len(b)) {
		return nil, fmt.Errorf("kfx: bad entity header length %d", n)
	}
	return b[n:], nil
}
