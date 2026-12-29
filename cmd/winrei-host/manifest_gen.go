//go:build ignore

// This program wraps app.manifest in rsrc_windows_amd64.syso, the only form
// in which the Go linker takes a Windows resource. It needs no C toolchain,
// and the same manifest always gives the same bytes.
package main

import (
	"bytes"
	"encoding/binary"
	"log"
	"os"
)

func main() {
	manifest, err := os.ReadFile("app.manifest")
	if err != nil {
		log.Fatal(err)
	}
	manifest = bytes.ReplaceAll(manifest, []byte("\r\n"), []byte("\n"))
	const (
		sub               = 1 << 31
		directory, header = 24, 20 + 40
		entry, data       = 3 * directory, 3*directory + 16
	)
	padding := -len(manifest) & 3
	relocation := uint32(header + data + len(manifest) + padding)
	section := [8]byte{'.', 'r', 's', 'r', 'c'}
	var out bytes.Buffer
	for _, part := range []any{
		// The file: amd64, one section, one symbol.
		[2]uint16{0x8664, 1}, [3]uint32{0, relocation + 10, 1}, [2]uint16{},
		// The section: its size, place and one relocation. Initialized, readable data.
		section, [6]uint32{0, 0, relocation - header, header, relocation, 0}, [2]uint16{1, 0}, uint32(0x40000040),
		// The directories by type, ID and language: RT_MANIFEST, 1, en-US.
		[3]uint32{}, [2]uint16{0, 1}, [2]uint32{24, sub | directory},
		[3]uint32{}, [2]uint16{0, 1}, [2]uint32{1, sub | 2*directory},
		[3]uint32{}, [2]uint16{0, 1}, [2]uint32{0x409, entry},
		[4]uint32{data, uint32(len(manifest))}, manifest, make([]byte, padding),
		// The linker turns the offset of the data into an address.
		[2]uint32{entry, 0}, uint16(3),
		// The section symbol and an empty string table.
		section, uint32(0), [2]uint16{1, 0}, [2]uint8{3, 0}, uint32(4),
	} {
		if err := binary.Write(&out, binary.LittleEndian, part); err != nil {
			log.Fatal(err)
		}
	}
	if err := os.WriteFile("rsrc_windows_amd64.syso", out.Bytes(), 0o644); err != nil {
		log.Fatal(err)
	}
}
