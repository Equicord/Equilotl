package installer

import (
	"bytes"
	"encoding/binary"
	"errors"
)

const (
	machoMagic32 = 0xfeedface
	machoMagic64 = 0xfeedfacf
	fatMagic     = 0xcafebabe
	fatMagic64   = 0xcafebabf
	lcLoadDylib  = 0xc
	lcSegment32  = 0x1
	lcSegment64  = 0x19
	dylibNameOff = 24
)

type machoSlice struct {
	data  []byte
	bo    binary.ByteOrder
	is64  bool
	hsize int
}

func parseMachoSlice(data []byte) (machoSlice, error) {
	if len(data) < 32 {
		return machoSlice{}, errors.New("not a Mach-O slice")
	}
	switch binary.LittleEndian.Uint32(data) {
	case machoMagic64:
		return machoSlice{data, binary.LittleEndian, true, 32}, nil
	case machoMagic32:
		return machoSlice{data, binary.LittleEndian, false, 28}, nil
	}
	switch binary.BigEndian.Uint32(data) {
	case machoMagic64:
		return machoSlice{data, binary.BigEndian, true, 32}, nil
	case machoMagic32:
		return machoSlice{data, binary.BigEndian, false, 28}, nil
	}
	return machoSlice{}, errors.New("not a Mach-O slice")
}

func (m machoSlice) ncmds() uint32      { return m.bo.Uint32(m.data[16:]) }
func (m machoSlice) sizeofcmds() uint32 { return m.bo.Uint32(m.data[20:]) }

func (m machoSlice) align() int {
	if m.is64 {
		return 8
	}
	return 4
}

func (m machoSlice) firstContentOffset() (uint64, error) {
	lowest := uint64(len(m.data))
	found := false
	p := m.hsize
	for i := uint32(0); i < m.ncmds(); i++ {
		if p+8 > len(m.data) {
			return 0, errors.New("load command out of range")
		}
		cmd := m.bo.Uint32(m.data[p:])
		sz := int(m.bo.Uint32(m.data[p+4:]))
		if sz < 8 || p+sz > len(m.data) {
			return 0, errors.New("bad load command size")
		}
		if cmd == lcSegment64 {
			nsects := m.bo.Uint32(m.data[p+64:])
			s := p + 72
			for j := uint32(0); j < nsects; j++ {
				off := uint64(m.bo.Uint32(m.data[s+48:]))
				if off > 0 && off < lowest {
					lowest, found = off, true
				}
				s += 80
			}
		} else if cmd == lcSegment32 {
			nsects := m.bo.Uint32(m.data[p+48:])
			s := p + 56
			for j := uint32(0); j < nsects; j++ {
				off := uint64(m.bo.Uint32(m.data[s+40:]))
				if off > 0 && off < lowest {
					lowest, found = off, true
				}
				s += 68
			}
		}
		p += sz
	}
	if !found {
		return 0, errors.New("could not find first section offset")
	}
	return lowest, nil
}

func (m machoSlice) hasDylib(name string) bool {
	p := m.hsize
	for i := uint32(0); i < m.ncmds(); i++ {
		if p+8 > len(m.data) {
			return false
		}
		cmd := m.bo.Uint32(m.data[p:])
		sz := int(m.bo.Uint32(m.data[p+4:]))
		if sz < 8 || p+sz > len(m.data) {
			return false
		}
		if cmd == lcLoadDylib {
			off := int(m.bo.Uint32(m.data[p+8:]))
			if off >= 8 && p+off <= p+sz {
				s := m.data[p+off : p+sz]
				if i := bytes.IndexByte(s, 0); i >= 0 {
					s = s[:i]
				}
				if string(s) == name {
					return true
				}
			}
		}
		p += sz
	}
	return false
}

func (m machoSlice) insertDylib(name string) error {
	if m.hasDylib(name) {
		return nil
	}
	a := m.align()
	cmdsize := dylibNameOff + len(name) + 1
	cmdsize = (cmdsize + a - 1) &^ (a - 1)
	end := m.hsize + int(m.sizeofcmds())
	if end+cmdsize > len(m.data) {
		return errors.New("no room for load command")
	}
	first, err := m.firstContentOffset()
	if err != nil {
		return err
	}
	if uint64(end+cmdsize) > first {
		return errors.New("no free space after load commands for a new dylib")
	}
	b := m.data[end : end+cmdsize]
	for i := range b {
		b[i] = 0
	}
	m.bo.PutUint32(b[0:], lcLoadDylib)
	m.bo.PutUint32(b[4:], uint32(cmdsize))
	m.bo.PutUint32(b[8:], dylibNameOff)
	m.bo.PutUint32(b[12:], 2)
	m.bo.PutUint32(b[16:], 0)
	m.bo.PutUint32(b[20:], 0)
	copy(b[dylibNameOff:], name)
	m.bo.PutUint32(m.data[16:], m.ncmds()+1)
	m.bo.PutUint32(m.data[20:], m.sizeofcmds()+uint32(cmdsize))
	return nil
}

func machoForEachSlice(data []byte, fn func(machoSlice) error) error {
	be := binary.BigEndian
	magic := be.Uint32(data)
	if magic != fatMagic && magic != fatMagic64 {
		m, err := parseMachoSlice(data)
		if err != nil {
			return err
		}
		return fn(m)
	}
	is64 := magic == fatMagic64
	n := int(be.Uint32(data[4:]))
	p := 8
	for i := 0; i < n; i++ {
		var off, size uint64
		if is64 {
			off = be.Uint64(data[p+8:])
			size = be.Uint64(data[p+16:])
			p += 32
		} else {
			off = uint64(be.Uint32(data[p+8:]))
			size = uint64(be.Uint32(data[p+12:]))
			p += 20
		}
		if off+size > uint64(len(data)) {
			return errors.New("fat slice out of range")
		}
		m, err := parseMachoSlice(data[off : off+size])
		if err != nil {
			return err
		}
		if err := fn(m); err != nil {
			return err
		}
	}
	return nil
}

func machoInsertDylib(data []byte, name string) ([]byte, error) {
	out := append([]byte(nil), data...)
	if err := machoForEachSlice(out, func(m machoSlice) error { return m.insertDylib(name) }); err != nil {
		return nil, err
	}
	return out, nil
}

func machoHasDylib(data []byte, name string) bool {
	all := true
	any := false
	err := machoForEachSlice(data, func(m machoSlice) error {
		any = true
		if !m.hasDylib(name) {
			all = false
		}
		return nil
	})
	return err == nil && any && all
}
