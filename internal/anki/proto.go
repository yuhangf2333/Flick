package anki

import (
	"encoding/binary"
	"errors"
)

// A minimal reader of protobuf's wire format: Anki keeps its package
// metadata, media list and newer collections' configuration as protobuf
// messages, of which the importer reads a handful of fields.

var errProto = errors.New("anki: malformed protobuf message")

// protoField is one field of a message: a varint, a fixed-size number or
// length-delimited bytes.
type protoField struct {
	num   int
	wire  int
	value uint64 // varint and fixed values
	bytes []byte // length-delimited values
}

func protoFields(b []byte, fn func(protoField) error) error {
	for len(b) > 0 {
		key, n := binary.Uvarint(b)
		if n <= 0 {
			return errProto
		}
		b = b[n:]
		f := protoField{num: int(key >> 3), wire: int(key & 7)}
		switch f.wire {
		case 0:
			f.value, n = binary.Uvarint(b)
			if n <= 0 {
				return errProto
			}
			b = b[n:]
		case 1:
			if len(b) < 8 {
				return errProto
			}
			f.value = binary.LittleEndian.Uint64(b)
			b = b[8:]
		case 2:
			l, n := binary.Uvarint(b)
			if n <= 0 || l > uint64(len(b)-n) {
				return errProto
			}
			f.bytes = b[n : n+int(l)]
			b = b[n+int(l):]
		case 5:
			if len(b) < 4 {
				return errProto
			}
			f.value = uint64(binary.LittleEndian.Uint32(b))
			b = b[4:]
		default:
			return errProto
		}
		if err := fn(f); err != nil {
			return err
		}
	}
	return nil
}
