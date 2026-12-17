package main

import (
	"bytes"
	"debug/elf"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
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

func installPhoenixLib(exe string, lib []byte) error {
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
		Log.Info("Phoenix executable already patched, refreshed", phoenixLibName)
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
	Log.Info("Patched Phoenix executable to load", phoenixLibName)
	return nil
}

func uninstallPhoenixLib(exe string) error {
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
		Log.Info("Restored original Phoenix executable")
	} else {
		Log.Warn("Phoenix executable changed since patching, leaving it untouched")
	}

	os.Remove(recPath)
	os.Remove(filepath.Join(dir, phoenixLibName))
	return nil
}

func isPhoenixPatched(exe string) bool {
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
