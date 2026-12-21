package installer

import (
	"bytes"
	"equilotl/log"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	path "path/filepath"
	"strings"
)

func desktopBuilt(root string) bool {
	file := path.Join(root, "dist", "desktop", "patcher.js")
	info, err := os.Stat(file)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	f, err := os.Open(file)
	if err != nil {
		return false
	}
	defer f.Close()
	header, err := io.ReadAll(io.LimitReader(f, 256))
	return err == nil && bytes.HasPrefix(header, []byte("// Equicord ")) && buildHash.Match(header)
}

func (di *DiscordInstall) BuildDev(root string, pull bool) error {
	if root == "" || di.CheckInstall().DevRoot != root {
		return errors.New("The Equicord checkout changed. Refresh and try again.")
	}
	if os.Geteuid() == 0 {
		return errors.New("Run Equilotl as a normal user to build Equicord.")
	}
	if pull {
		if _, err := os.Stat(path.Join(root, ".git")); err != nil {
			return fmt.Errorf("Cannot open the Equicord Git checkout: %w", err)
		}
		status := exec.Command("git", "status", "--porcelain", "--untracked-files=normal", "--ignore-submodules=none")
		status.Dir = root
		changes, err := status.Output()
		if err != nil {
			return fmt.Errorf("Cannot check Git status in %s: %w", root, err)
		}
		if len(changes) != 0 {
			return errors.New("Commit or stash local changes and untracked files before pulling, or use Rebuild Equicord.")
		}
		log.App.Info("Pulling Equicord in", root)
		update := exec.Command("git", "pull", "--ff-only", "--no-rebase", "--no-autostash")
		update.Dir = root
		update.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
		if output, err := update.CombinedOutput(); err != nil {
			return fmt.Errorf("Git pull failed: %w\n%s", err, strings.TrimSpace(string(output)))
		}
	}
	cmd := exec.Command("pnpm", "run", "build")
	cmd.Dir = root
	log.App.Info("Building Equicord in", root)
	output, err := cmd.CombinedOutput()
	if err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return errors.New("Install pnpm and restart Equilotl.")
		}
		return fmt.Errorf("pnpm run build failed: %w\n%s", err, strings.TrimSpace(string(output[max(0, len(output)-4096):])))
	}
	if !desktopBuilt(root) {
		return errors.New("The build did not produce an Equicord desktop patcher.")
	}
	if !di.IsPatched {
		return di.Patch(NewDownload(), false)
	}
	return nil
}
