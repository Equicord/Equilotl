/*
 * SPDX-License-Identifier: GPL-3.0
 * Vencord Installer, a cross platform gui/cli app for installing Vencord
 * Copyright (c) 2023 Vendicated and Vencord contributors
 */

package installer

import (
	"equilotl/installer/internal/appversion"
	"equilotl/installer/phoenix"
	"equilotl/log"
	"errors"
	"os"
	path "path/filepath"
	"strings"
	"sync"
)

var windowsNames = map[string]string{
	"stable": "Discord",
	"ptb":    "DiscordPTB",
	"canary": "DiscordCanary",
	"dev":    "DiscordDevelopment",
}

var killLock sync.Mutex

func parseDiscordNew(p, branch string, isFlatpak bool) *DiscordInstall {
	return nil
}

func parseDiscord(p, branch string) *DiscordInstall {
	entries, err := os.ReadDir(p)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			log.Scan.Warn("Error during readdir "+p+":", err)
		}
		return nil
	}

	isPatched := false
	resourcesPath := ""
	var latestVer []int
	for _, dir := range entries {
		if !dir.IsDir() || !strings.HasPrefix(dir.Name(), "app-") {
			continue
		}
		resources := path.Join(p, dir.Name(), "resources")
		if !existsFile(resources) {
			continue
		}
		dirIsPatched := isResourcesFolderPatched(resources)
		if !dirIsPatched && !isResourcesFolderValid(resources) {
			continue
		}
		ver := appversion.Parse(dir.Name())
		if ver == nil {
			continue
		}
		if resourcesPath == "" || appversion.Compare(ver, latestVer) > 0 {
			resourcesPath = resources
			isPatched = dirIsPatched
			latestVer = ver
		}
	}

	if resourcesPath == "" {
		return nil
	}

	if branch == "" {
		branch = getBranch(p)
	}

	return &DiscordInstall{
		Path:          p,
		Branch:        branch,
		resourcesPath: resourcesPath,
		IsPatched:     isPatched,
		IsFlatpak:     false,
	}
}

func FindDiscords() []*DiscordInstall {
	var discords []*DiscordInstall

	appData := os.Getenv("LOCALAPPDATA")
	if appData == "" {
		log.Scan.Error("%LOCALAPPDATA% is empty???????")
		return discords
	}

	for _, branch := range []string{"stable", "ptb", "canary", "dev"} {
		p := path.Join(appData, windowsNames[branch])
		if discord := findPhoenix(p, branch); discord != nil {
			log.Scan.Debug("Found Discord Phoenix install at ", p)
			discords = append(discords, discord)
		} else if discord := parseDiscord(p, branch); discord != nil {
			log.Scan.Debug("Found Discord install at ", p)
			discords = append(discords, discord)
		}
	}

	p := path.Join(appData, "DiscordPhoenix")
	if exe, channel := phoenix.ParseApp(path.Join(p, "app")); exe != "" {
		log.Scan.Debug("Found Discord Phoenix install at ", p)
		discords = append(discords, &DiscordInstall{
			Path:          p,
			Branch:        channel,
			resourcesPath: path.Join(p, "app"),
			phoenixExe:    exe,
			IsPatched:     phoenix.IsPatched(exe),
		})
	}
	return discords
}

func preparePatch(di *DiscordInstall) {
	killLock.Lock()
	defer killLock.Unlock()

	info := di.findRunningInstance()
	if info == nil {
		log.Process.Debug("No running Discord process found for", di.Path)
		return
	}

	if di.relaunchInfo == nil {
		di.relaunchInfo = info
	}

	log.Process.Debug("Stopping running Discord instance at", di.Path, "pids:", info.pids)
	if err := killRunningInstance(di, info); err != nil {
		log.Process.Warn("Failed to stop Discord:", err)
	}
}

func fixOwnership(_ string) error {
	return nil
}

// https://github.com/Equicord/Equilotl/issues/9

func CheckScuffedInstall() bool {
	username := os.Getenv("USERNAME")
	programData := os.Getenv("PROGRAMDATA")
	for _, discordName := range windowsNames {
		if existsFile(path.Join(programData, username, discordName)) {
			return true
		}
	}
	return false
}
