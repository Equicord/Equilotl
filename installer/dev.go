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

func (di *DiscordInstall) BuildDev(root string) error {
	if root == "" || di.CheckInstall().DevRoot != root {
		return errors.New("The Equicord checkout changed. Refresh and try again.")
	}
	if os.Geteuid() == 0 {
		return errors.New("Run Equilotl as a normal user to build Equicord.")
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
