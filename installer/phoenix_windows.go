package installer

import (
	"debug/pe"
	"encoding/binary"
	"equilotl/log"
	"errors"
	"fmt"
	"os"
	path "path/filepath"
	"strconv"
	"strings"
)

const phoenixLibName = "equicord.dll"
const loadLibrarySearchApplicationDir = 0x0200

func isPhoenixPatched(exe string) bool {
	return existsFile(path.Join(path.Dir(exe), "version.dll"))
}

// Windows only loads version.dll from the app folder with this bit set in DependentLoadFlags (load config + 0x4E).
func phoenixLoadFlags(exe string) (offset int64, value uint16, build uint32, err error) {
	f, err := pe.Open(exe)
	if err != nil {
		return
	}
	defer f.Close()

	opt, ok := f.OptionalHeader.(*pe.OptionalHeader64)
	if !ok || opt.NumberOfRvaAndSizes <= pe.IMAGE_DIRECTORY_ENTRY_LOAD_CONFIG || opt.DataDirectory[pe.IMAGE_DIRECTORY_ENTRY_LOAD_CONFIG].VirtualAddress == 0 {
		err = errors.New("No load config found in " + exe)
		return
	}
	rva := opt.DataDirectory[pe.IMAGE_DIRECTORY_ENTRY_LOAD_CONFIG].VirtualAddress
	for _, s := range f.Sections {
		if s.VirtualAddress <= rva && rva < s.VirtualAddress+s.VirtualSize {
			b := make([]byte, 2)
			if _, err = s.ReadAt(b, int64(rva-s.VirtualAddress)+0x4E); err != nil {
				return
			}
			return int64(s.Offset) + int64(rva-s.VirtualAddress) + 0x4E, binary.LittleEndian.Uint16(b), f.TimeDateStamp, nil
		}
	}
	err = errors.New("No load config found in " + exe)
	return
}

func installPhoenixLib(exe string, lib []byte) error {
	app := path.Dir(exe)
	offset, value, build, err := phoenixLoadFlags(exe)
	if err != nil {
		return err
	}

	f, err := os.OpenFile(exe, os.O_RDWR, 0)
	if err != nil {
		return errors.New("Close Discord Phoenix and try again. " + err.Error())
	}
	defer f.Close()

	staged := path.Join(app, "version.dll.new")
	err = os.WriteFile(staged, lib, 0644)
	if err == nil {
		err = os.Rename(staged, path.Join(app, "version.dll"))
	}
	if err != nil {
		_ = os.Remove(staged)
		return checkSharingViolation(err)
	}

	if value&loadLibrarySearchApplicationDir != 0 {
		return nil
	}

	if err = os.WriteFile(path.Join(app, "equicord-loadcfg.bak"), []byte(fmt.Sprintf("%d %d %d", offset, value, build)), 0644); err != nil {
		return err
	}
	b := binary.LittleEndian.AppendUint16(nil, value|loadLibrarySearchApplicationDir)
	if _, err = f.WriteAt(b, offset); err != nil {
		return err
	}
	return f.Sync()
}

func uninstallPhoenixLib(exe string) error {
	app := path.Dir(exe)
	bak := path.Join(app, "equicord-loadcfg.bak")

	var saved []uint64
	if text, err := os.ReadFile(bak); err == nil {
		for _, field := range strings.Fields(string(text)) {
			n, err := strconv.ParseUint(field, 10, 64)
			if err != nil {
				break
			}
			saved = append(saved, n)
		}
	}

	f, err := os.OpenFile(exe, os.O_RDWR, 0)
	if err != nil {
		return errors.New("Close Discord Phoenix and try again. " + err.Error())
	}
	defer f.Close()

	if err = os.Remove(path.Join(app, "version.dll")); err != nil && !errors.Is(err, os.ErrNotExist) {
		return checkSharingViolation(err)
	}

	if len(saved) >= 2 {
		offset, value, build, err := phoenixLoadFlags(exe)
		if err != nil {
			return err
		}
		samePlace := uint64(offset) == saved[0] && (len(saved) < 3 || uint64(build) == saved[2])
		switch {
		case samePlace && saved[1]&loadLibrarySearchApplicationDir == 0 && uint64(value) == saved[1]|loadLibrarySearchApplicationDir:
			if _, err = f.WriteAt(binary.LittleEndian.AppendUint16(nil, uint16(saved[1])), offset); err != nil {
				return err
			}
			if err = f.Sync(); err != nil {
				return err
			}
		case uint64(offset) == saved[0] && uint64(value) == saved[1]:
		case samePlace:
			log.Patch.Warn("Discord Phoenix's load flags changed since install, leaving them as they are")
		default:
			log.Patch.Warn("Discord Phoenix was updated since install, leaving its load flags alone")
		}
	}

	if err = os.Remove(bak); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
