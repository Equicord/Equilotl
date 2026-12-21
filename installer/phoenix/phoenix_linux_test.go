package phoenix

import (
	"bytes"
	"debug/elf"
	"os"
	"path/filepath"
	"testing"
)

func TestPhoenixLauncher(t *testing.T) {
	script := []byte("#!/bin/bash\nexec \"$HERE/Discord.bin\" \"$@\"\n")
	root := t.TempDir()
	for _, version := range []string{"phoenix-1.9", "phoenix-1.10"} {
		dir := filepath.Join(root, version)
		if err := os.Mkdir(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "discord-packaging.json"), []byte("{\"runtime_executable\":\"Discord\"}"), 0644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "Discord"), script, 0755); err != nil {
			t.Fatal(err)
		}
	}
	dir, launcher := Find(root)
	if launcher != filepath.Join(root, "phoenix-1.10", "Discord") {
		t.Fatalf("unexpected launcher %q", launcher)
	}
	if _, err := elf.Open(launcher); err == nil {
		t.Fatal("expected an ELF error")
	} else {
		t.Log(err)
	}
	if err := Install(launcher, []byte("test")); err == nil {
		t.Fatal("missing runtime accepted")
	}
	if _, err := os.Stat(filepath.Join(dir, LibName)); !os.IsNotExist(err) {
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
	if err = Install(launcher, []byte("test")); err == nil {
		t.Fatal("ambiguous runtime accepted")
	}
	if err = os.WriteFile(launcher, script, 0755); err != nil {
		t.Fatal(err)
	}
	if err = Install(launcher, []byte("test")); err != nil {
		t.Fatal(err)
	}
	if !IsPatched(launcher) || !IsPatched(binary) {
		t.Fatal("patch not detected")
	}
	if err = Uninstall(launcher); err != nil {
		t.Fatal(err)
	}
	for file, want := range map[string][]byte{launcher: script, binary: original} {
		got, err := os.ReadFile(file)
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("%s was changed", file)
		}
	}
}
