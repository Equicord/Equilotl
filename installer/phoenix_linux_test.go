package installer

import (
	"bytes"
	"debug/elf"
	"os"
	"path/filepath"
	"testing"
)

func TestPhoenixLauncher(t *testing.T) {
	dir := t.TempDir()
	launcher := filepath.Join(dir, "Discord")
	script := []byte("#!/bin/bash\nexec \"$HERE/Discord.bin\" \"$@\"\n")
	if err := os.WriteFile(launcher, script, 0755); err != nil {
		t.Fatal(err)
	}
	if _, err := elf.Open(launcher); err == nil {
		t.Fatal("expected an ELF error")
	} else {
		t.Log(err)
	}
	if err := installPhoenixLib(launcher, []byte("test")); err == nil {
		t.Fatal("missing runtime accepted")
	}
	if _, err := os.Stat(filepath.Join(dir, phoenixLibName)); !os.IsNotExist(err) {
		t.Fatal("library written without runtime")
	}
	original, err := os.ReadFile("/bin/true")
	if err != nil {
		t.Fatal(err)
	}
	binary := launcher + ".bin"
	if err = os.WriteFile(binary, original, 0755); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(launcher, append(script, []byte("exec ./other\n")...), 0755); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "other"), original, 0755); err != nil {
		t.Fatal(err)
	}
	if err = installPhoenixLib(launcher, []byte("test")); err == nil {
		t.Fatal("ambiguous runtime accepted")
	}
	if err = os.WriteFile(launcher, script, 0755); err != nil {
		t.Fatal(err)
	}
	if err = installPhoenixLib(launcher, []byte("test")); err != nil {
		t.Fatal(err)
	}
	if !isPhoenixPatched(launcher) || !isPhoenixPatched(binary) {
		t.Fatal("patch not detected")
	}
	if err = uninstallPhoenixLib(launcher); err != nil {
		t.Fatal(err)
	}
	for file, want := range map[string][]byte{launcher: script, binary: original} {
		got, err := os.ReadFile(file)
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("%s was changed", file)
		}
	}
}
