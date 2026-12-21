package installer

import (
	"bytes"
	"debug/elf"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

const (
	dtNull   = 0
	dtNeeded = 1
	dtStrtab = 5
	dtDebug  = 21
)

type elfEdit struct {
	off  int64
	orig []byte
	data []byte
}

type dynEnt struct {
	tag int64
	val uint64
	off int64
}

type dynPlan struct {
	ents        []dynEnt
	strtabVaddr uint64
	strtabOff   int64
	debugOff    int64
	ro          *elf.Prog
	roIndex     int
	phoff       uint64
	phentsize   uint16
	stringOff   int64
	stringVaddr uint64
	gap         int64
}

func readAt(r io.ReaderAt, off int64, n int) ([]byte, error) {
	b := make([]byte, n)
	if _, err := r.ReadAt(b, off); err != nil {
		return nil, err
	}
	return b, nil
}

func planDynamic(r io.ReaderAt, f *elf.File) (*dynPlan, error) {
	if f.Class != elf.ELFCLASS64 || f.ByteOrder != binary.LittleEndian {
		return nil, errors.New("only little-endian ELF64 is supported")
	}
	hdr, err := readAt(r, 0, 64)
	if err != nil {
		return nil, err
	}
	p := &dynPlan{
		phoff:     binary.LittleEndian.Uint64(hdr[0x20:]),
		phentsize: binary.LittleEndian.Uint16(hdr[0x36:]),
	}

	var dyn *elf.Prog
	for _, prog := range f.Progs {
		if prog.Type == elf.PT_DYNAMIC {
			dyn = prog
			break
		}
	}
	if dyn == nil {
		return nil, errors.New("no PT_DYNAMIC segment")
	}
	raw, err := readAt(r, int64(dyn.Off), int(dyn.Filesz))
	if err != nil {
		return nil, err
	}
	for i := 0; i+16 <= len(raw); i += 16 {
		tag := int64(binary.LittleEndian.Uint64(raw[i:]))
		val := binary.LittleEndian.Uint64(raw[i+8:])
		off := int64(dyn.Off) + int64(i)
		p.ents = append(p.ents, dynEnt{tag, val, off})
		switch tag {
		case dtStrtab:
			p.strtabVaddr = val
		case dtDebug:
			if p.debugOff == 0 {
				p.debugOff = off
			}
		}
		if tag == dtNull {
			break
		}
	}
	if p.strtabVaddr == 0 {
		return nil, errors.New("no DT_STRTAB")
	}

	for i, prog := range f.Progs {
		if prog.Type == elf.PT_LOAD && p.strtabVaddr >= prog.Vaddr && p.strtabVaddr < prog.Vaddr+prog.Filesz {
			p.ro = prog
			p.roIndex = i
			break
		}
	}
	if p.ro == nil {
		return nil, errors.New("no load segment maps DT_STRTAB")
	}
	p.strtabOff = int64(p.strtabVaddr - p.ro.Vaddr + p.ro.Off)
	p.stringOff = int64(p.ro.Off + p.ro.Filesz)
	p.stringVaddr = p.ro.Vaddr + p.ro.Filesz

	fileGap := int64(1) << 62
	memGap := int64(1) << 62
	for _, prog := range f.Progs {
		if prog.Filesz > 0 && int64(prog.Off) >= p.stringOff {
			if g := int64(prog.Off) - p.stringOff; g < fileGap {
				fileGap = g
			}
		}
		if prog.Memsz > 0 && prog.Vaddr > p.stringVaddr {
			if g := int64(prog.Vaddr - p.stringVaddr); g < memGap {
				memGap = g
			}
		}
	}
	p.gap = fileGap
	if memGap < p.gap {
		p.gap = memGap
	}
	return p, nil
}

func hasNeeded(r io.ReaderAt, f *elf.File, name string) (bool, error) {
	p, err := planDynamic(r, f)
	if err != nil {
		return false, err
	}
	for _, e := range p.ents {
		if e.tag != dtNeeded {
			continue
		}
		b, err := readAt(r, p.strtabOff+int64(e.val), 256)
		if err != nil {
			continue
		}
		if i := bytes.IndexByte(b, 0); i >= 0 && string(b[:i]) == name {
			return true, nil
		}
	}
	return false, nil
}

// glibc reads DT_NEEDED as strtab+offset without bounding it to DT_STRSZ, so the
// new name can sit in free padding just past the read-only segment's file range.
func addNeededEdits(r io.ReaderAt, f *elf.File, name string) ([]elfEdit, error) {
	p, err := planDynamic(r, f)
	if err != nil {
		return nil, err
	}
	if p.debugOff == 0 {
		return nil, errors.New("no DT_DEBUG slot to reuse")
	}
	ext := int64(len(name) + 1)
	if p.gap < ext {
		return nil, fmt.Errorf("not enough padding after read-only segment: have %d need %d", p.gap, ext)
	}

	edits := make([]elfEdit, 0, 3)

	phdrOff := int64(p.phoff) + int64(p.roIndex)*int64(p.phentsize)
	seg := make([]byte, 16)
	binary.LittleEndian.PutUint64(seg[0:], p.ro.Filesz+uint64(ext))
	binary.LittleEndian.PutUint64(seg[8:], p.ro.Memsz+uint64(ext))
	e, err := mkEdit(r, phdrOff+32, seg)
	if err != nil {
		return nil, err
	}
	edits = append(edits, e)

	str := append([]byte(name), 0)
	if e, err = mkEdit(r, p.stringOff, str); err != nil {
		return nil, err
	}
	edits = append(edits, e)

	ent := make([]byte, 16)
	binary.LittleEndian.PutUint64(ent[0:], uint64(dtNeeded))
	binary.LittleEndian.PutUint64(ent[8:], p.stringVaddr-p.strtabVaddr)
	if e, err = mkEdit(r, p.debugOff, ent); err != nil {
		return nil, err
	}
	edits = append(edits, e)

	return edits, nil
}

func mkEdit(r io.ReaderAt, off int64, data []byte) (elfEdit, error) {
	orig, err := readAt(r, off, len(data))
	if err != nil {
		return elfEdit{}, err
	}
	return elfEdit{off: off, orig: orig, data: data}, nil
}
