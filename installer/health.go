package installer

import (
	"bytes"
	"context"
	"encoding/json"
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

type InstallHealth struct {
	Issue      string
	DevRoot    string
	NeedsBuild bool
}

func (di *DiscordInstall) CheckInstall() InstallHealth {
	if di.IsPhoenix() || (!di.IsPatched && !IsDevInstall) {
		return InstallHealth{}
	}
	invalid := InstallHealth{Issue: "We couldn't tell where Discord loads Equicord from."}
	target := patcher
	if di.IsPatched {
		file := path.Join(di.resourcesPath, "app.asar")
		if info, err := os.Stat(file); err == nil && info.IsDir() {
			file = path.Join(file, "index.js")
		}
		f, err := os.Open(file)
		if err != nil {
			return InstallHealth{Issue: "We couldn't open the file Discord uses to load Equicord."}
		}
		loader, err := io.ReadAll(io.LimitReader(f, 64*1024))
		f.Close()
		_, args, ok := bytes.Cut(loader, []byte("require("))
		if err != nil || !ok {
			return invalid
		}
		decoder := json.NewDecoder(bytes.NewReader(args))
		if decoder.Decode(&target) != nil || !bytes.HasPrefix(args[decoder.InputOffset():], []byte(")")) {
			return invalid
		}
		target = path.Clean(target)
	}
	health := InstallHealth{}
	if target == path.Join(patcher, "patcher.js") {
		target = patcher
	}
	if target == patcher && !IsDevInstall {
		if !BuildsComplete() {
			return InstallHealth{Issue: "Equicord is missing or incomplete. Click Repair to download it again."}
		}
	} else {
		if !path.IsAbs(target) || strings.HasPrefix(target, "\\\\") {
			return invalid
		}
		if path.Base(target) == "patcher.js" {
			target = path.Dir(target)
		}
		root := path.Dir(path.Dir(target))
		if target != path.Join(root, "dist", "desktop") {
			return invalid
		}
		data, err := os.ReadFile(path.Join(root, "package.json"))
		var pkg struct {
			Name    string
			Scripts struct{ Build string }
		}
		if err != nil || json.Unmarshal(data, &pkg) != nil || pkg.Name != "equicord" || pkg.Scripts.Build == "" {
			return invalid
		}
		health.DevRoot = root
		health.NeedsBuild = !desktopBuilt(root)
	}
	if di.IsFlatpak {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		id := getFlatpakAppId(di.Path)
		access, err := exec.CommandContext(ctx, "flatpak", "info", "--file-access="+target, id).Output()
		if err != nil {
			log.Scan.Warn("Couldn't check Discord's Flatpak permissions", err)
		} else if strings.TrimSpace(string(access)) == "hidden" {
			health.Issue = "Flatpak is blocking Discord from reading Equicord's files."
		}
	}
	return health
}
