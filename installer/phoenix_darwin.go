package installer

import (
	"crypto/sha256"
	"encoding/hex"
	"equilotl/log"
	"errors"
	"os"
	"os/exec"
	path "path/filepath"
)

const phoenixLibName = "libequicord.dylib"

const phoenixInstallName = "@executable_path/../Frameworks/" + phoenixLibName

func phoenixPaths(exe string) (contents, frameworks, dylib, backup, appBundle string) {
	macos := path.Dir(exe)
	contents = path.Dir(macos)
	frameworks = path.Join(contents, "Frameworks")
	dylib = path.Join(frameworks, phoenixLibName)
	appBundle = path.Dir(contents)
	backup = appBundle + ".equicord-backup"
	return
}

func installPhoenixLib(exe string, lib []byte) error {
	contents, frameworks, dylib, backup, appBundle := phoenixPaths(exe)

	exeBytes, err := os.ReadFile(exe)
	if err != nil {
		return err
	}

	if err = os.MkdirAll(frameworks, 0755); err != nil {
		return err
	}
	if err = os.WriteFile(dylib, lib, 0644); err != nil {
		return err
	}

	if !machoHasDylib(exeBytes, phoenixInstallName) {
		if err = os.MkdirAll(backup, 0755); err != nil {
			return err
		}
		if err = os.WriteFile(path.Join(backup, "Discord.orig"), exeBytes, 0644); err != nil {
			return err
		}
		if res, err := os.ReadFile(path.Join(contents, "_CodeSignature", "CodeResources")); err == nil {
			if err = os.WriteFile(path.Join(backup, "CodeResources.orig"), res, 0644); err != nil {
				return err
			}
		} else {
			_ = os.Remove(path.Join(backup, "CodeResources.orig"))
		}

		patched, err := machoInsertDylib(exeBytes, phoenixInstallName)
		if err != nil {
			return err
		}
		if err = os.WriteFile(exe+".new", patched, 0755); err != nil {
			return err
		}
		if err = os.Rename(exe+".new", exe); err != nil {
			return err
		}
	}

	entSrc := path.Join(backup, "Discord.orig")
	if !existsFile(entSrc) {
		entSrc = exe
	}
	entFile := ""
	if out, err := exec.Command("/usr/bin/codesign", "-d", "--entitlements", "-", "--xml", entSrc).Output(); err != nil {
		log.Patch.Warn("Could not read original entitlements, signing without them: " + err.Error())
	} else if len(out) > 0 {
		entFile = path.Join(os.TempDir(), "equicord-entitlements.plist")
		if err = os.WriteFile(entFile, out, 0644); err != nil {
			return err
		}
		defer os.Remove(entFile)
	}

	log.Patch.Debug("Signing " + phoenixLibName)
	if out, err := exec.Command("/usr/bin/codesign", "-f", "-s", "-", dylib).CombinedOutput(); err != nil {
		return errors.New("codesign dylib failed: " + string(out))
	}

	args := []string{"-f", "-s", "-"}
	if entFile != "" {
		args = append(args, "--entitlements", entFile)
	}
	args = append(args, appBundle)
	log.Patch.Debug("Re-signing " + appBundle)
	if out, err := exec.Command("/usr/bin/codesign", args...).CombinedOutput(); err != nil {
		return errors.New("codesign app failed: " + string(out))
	}

	signed, err := os.ReadFile(exe)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(signed)
	return os.WriteFile(path.Join(backup, "installed.sha256"), []byte(hex.EncodeToString(sum[:])), 0644)
}

func uninstallPhoenixLib(exe string) error {
	_, frameworks, dylib, backup, _ := phoenixPaths(exe)
	orig := path.Join(backup, "Discord.orig")
	if !existsFile(orig) {
		return nil
	}

	contents := path.Dir(frameworks)
	current, err := os.ReadFile(exe)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(current)
	want, _ := os.ReadFile(path.Join(backup, "installed.sha256"))

	if string(want) == hex.EncodeToString(sum[:]) {
		origBytes, err := os.ReadFile(orig)
		if err != nil {
			return err
		}
		if err = os.WriteFile(exe+".new", origBytes, 0755); err != nil {
			return err
		}
		if err = os.Rename(exe+".new", exe); err != nil {
			return err
		}
		if res, err := os.ReadFile(path.Join(backup, "CodeResources.orig")); err == nil {
			if err = os.WriteFile(path.Join(contents, "_CodeSignature", "CodeResources"), res, 0644); err != nil {
				return err
			}
		}
	} else {
		log.Patch.Warn("Discord Phoenix was updated since install, leaving its executable alone")
	}

	if err = os.Remove(dylib); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	_ = os.Remove(frameworks)
	return os.RemoveAll(backup)
}

func isPhoenixPatched(exe string) bool {
	b, err := os.ReadFile(exe)
	if err != nil {
		return false
	}
	return machoHasDylib(b, phoenixInstallName)
}
