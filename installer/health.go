package installer

import (
	"bytes"
	"context"
	"equilotl/log"
	"io"
	"os"
	"os/exec"
	path "path/filepath"
	"strings"
	"time"
)

func DataDir() string {
	return baseDir
}

func (di *DiscordInstall) InstallIssue() string {
	if !di.IsPatched {
		return ""
	}

	if di.IsPhoenix() {
		return ""
	}
	if !IsDevInstall && !BuildsComplete() {
		return "Some Equicord files are missing or empty. Repair will download a fresh copy."
	}

	f, err := os.Open(path.Join(di.resourcesPath, "app.asar"))
	if err != nil {
		return "Discord's Equicord loader is missing or unreadable."
	}
	defer f.Close()
	loader, err := io.ReadAll(io.LimitReader(f, 64*1024))
	if err != nil || !bytes.Contains(loader, []byte(loaderScript(patcher))) {
		return "Discord's loader is damaged or points to a different Equicord installation."
	}
	if di.IsFlatpak {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		id := getFlatpakAppId(di.Path)
		access, err := exec.CommandContext(ctx, "flatpak", "info", "--file-access="+patcher, id).Output()
		if err != nil {
			log.Scan.Warn("Failed to check Flatpak access", err)
		} else if strings.TrimSpace(string(access)) == "hidden" {
			return "Discord Flatpak cannot read Equicord's files. Repair will grant access."
		}
	}
	return ""
}
