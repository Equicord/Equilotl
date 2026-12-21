package installer

import (
	"bytes"
	"debug/elf"
	"encoding/json"
	"equilotl/log"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const phoenixLibName = "libequicord.so"
const phoenixRecordName = "equicord-patch.bak"

func phoenixNeeded() string { return "$ORIGIN/" + phoenixLibName }

type phoenixRecord struct {
	Regions []phoenixRegion `json:"regions"`
}

type phoenixRegion struct {
	Off     int64  `json:"off"`
	Orig    []byte `json:"orig"`
	Patched []byte `json:"patched"`
}

var launcherPaths = regexp.MustCompile("[$][a-zA-Z_][a-zA-Z0-9_]*|[a-zA-Z0-9_./-]+")

func phoenixBinary(exe string) (string, error) {
	f, err := os.Open(exe)
	if err != nil {
		return "", err
	}
	data, err := io.ReadAll(io.LimitReader(f, 64*1024))
	f.Close()
	if err != nil {
		return "", err
	}
	if bytes.HasPrefix(data, []byte(elf.ELFMAG)) {
		return exe, nil
	}
	if !bytes.HasPrefix(data, []byte("#!")) {
		return "", errors.New("invalid Phoenix executable: " + exe)
	}
	dir := filepath.Dir(exe)
	var binary string
	script := strings.ReplaceAll(string(data), "$0", filepath.Base(exe))
	for line := range strings.SplitSeq(script, "\n") {
		line, _, _ = strings.Cut(line, "#")
		for _, word := range launcherPaths.FindAllString(line, -1) {
			name := strings.TrimPrefix(word, "/")
			if name == "." || !filepath.IsLocal(name) || strings.Contains(name, "..") {
				continue
			}
			candidate := filepath.Join(dir, name)
			if candidate == binary || candidate == exe {
				continue
			}
			info, err := os.Lstat(candidate)
			if err != nil || !info.Mode().IsRegular() || info.Mode()&0111 == 0 {
				continue
			}
			resolved, err := filepath.EvalSymlinks(candidate)
			if err != nil || resolved != candidate {
				continue
			}
			bin, err := elf.Open(candidate)
			if err != nil {
				continue
			}
			bin.Close()
			for _, prog := range bin.Progs {
				if prog.Type != elf.PT_INTERP {
					continue
				}
				if binary != "" {
					return "", errors.New("multiple Phoenix executables in " + exe)
				}
				binary = candidate
			}
		}
	}
	if binary == "" {
		return "", errors.New("could not find the Phoenix executable referenced by " + exe)
	}
	return binary, nil
}

func installPhoenixLib(exe string, lib []byte) error {
	exe, err := phoenixBinary(exe)
	if err != nil {
		return err
	}
	dir := filepath.Dir(exe)
	if err := writeFileAtomic(filepath.Join(dir, phoenixLibName), lib, 0644); err != nil {
		return err
	}

	f, err := os.Open(exe)
	if err != nil {
		return err
	}
	defer f.Close()
	ef, err := elf.NewFile(f)
	if err != nil {
		return err
	}
	defer ef.Close()

	if ok, err := hasNeeded(f, ef, phoenixNeeded()); err != nil {
		return err
	} else if ok {
		log.Patch.Info("Phoenix executable already patched, refreshed", phoenixLibName)
		return nil
	}

	edits, err := addNeededEdits(f, ef, phoenixNeeded())
	if err != nil {
		return err
	}

	rec := phoenixRecord{}
	for _, e := range edits {
		rec.Regions = append(rec.Regions, phoenixRegion{Off: e.off, Orig: e.orig, Patched: e.data})
	}
	recData, err := json.Marshal(rec)
	if err != nil {
		return err
	}

	if err := writeExe(exe, edits, false); err != nil {
		return err
	}
	if err := writeFileAtomic(filepath.Join(dir, phoenixRecordName), recData, 0644); err != nil {
		return err
	}
	log.Patch.Info("Patched Phoenix executable to load", phoenixLibName)
	return nil
}

func uninstallPhoenixLib(exe string) error {
	exe, err := phoenixBinary(exe)
	if err != nil {
		return err
	}
	dir := filepath.Dir(exe)
	recPath := filepath.Join(dir, phoenixRecordName)

	data, err := os.ReadFile(recPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			os.Remove(filepath.Join(dir, phoenixLibName))
			return nil
		}
		return err
	}
	var rec phoenixRecord
	if err := json.Unmarshal(data, &rec); err != nil {
		return err
	}

	f, err := os.Open(exe)
	if err != nil {
		return err
	}
	intact := true
	for _, r := range rec.Regions {
		cur, err := readAt(f, r.Off, len(r.Patched))
		if err != nil || !bytes.Equal(cur, r.Patched) {
			intact = false
			break
		}
	}
	f.Close()

	if intact {
		edits := make([]elfEdit, 0, len(rec.Regions))
		for _, r := range rec.Regions {
			edits = append(edits, elfEdit{off: r.Off, orig: r.Orig, data: r.Patched})
		}
		if err := writeExe(exe, edits, true); err != nil {
			return err
		}
		log.Patch.Info("Restored original Phoenix executable")
	} else {
		log.Patch.Warn("Phoenix executable changed since patching, leaving it untouched")
	}

	os.Remove(recPath)
	os.Remove(filepath.Join(dir, phoenixLibName))
	return nil
}

func isPhoenixPatched(exe string) bool {
	exe, err := phoenixBinary(exe)
	if err != nil {
		return false
	}
	f, err := os.Open(exe)
	if err != nil {
		return false
	}
	defer f.Close()
	ef, err := elf.NewFile(f)
	if err != nil {
		return false
	}
	defer ef.Close()
	ok, err := hasNeeded(f, ef, phoenixNeeded())
	return err == nil && ok
}

func writeExe(exe string, edits []elfEdit, useOrig bool) error {
	dir := filepath.Dir(exe)
	mode := os.FileMode(0755)
	if fi, err := os.Stat(exe); err == nil {
		mode = fi.Mode().Perm()
	}

	src, err := os.Open(exe)
	if err != nil {
		return err
	}
	defer src.Close()

	tmp, err := os.CreateTemp(dir, phoenixLibName+".tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer func() {
		tmp.Close()
		os.Remove(tmpPath)
	}()

	if _, err := io.Copy(tmp, src); err != nil {
		return err
	}
	for _, e := range edits {
		b := e.data
		if useOrig {
			b = e.orig
		}
		if _, err := tmp.WriteAt(b, e.off); err != nil {
			return err
		}
	}
	if err := tmp.Sync(); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpPath, mode); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, exe); err != nil {
		return err
	}
	return nil
}

func writeFileAtomic(path string, data []byte, mode os.FileMode) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, filepath.Base(path)+".tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmpPath)
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		os.Remove(tmpPath)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpPath)
		return err
	}
	if err := os.Chmod(tmpPath, mode); err != nil {
		os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		os.Remove(tmpPath)
		return err
	}
	return nil
}
