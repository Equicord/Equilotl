/*
 * SPDX-License-Identifier: GPL-3.0
 * Vencord Installer, a cross platform gui/cli app for installing Vencord
 * Copyright (c) 2023 Vendicated and Vencord contributors
 */

package main

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"os/user"
	path "path/filepath"
	"strconv"
	"strings"
)

var (
	Home        string
	ConfigHome  string
	DiscordDirs []string
)

func init() {
	// If ran as root, the HOME environment variable will be that of root.
	// SUDO_USER and DOAS_USER tell us the actual user
	var sudoUser = os.Getenv("SUDO_USER")
	if sudoUser == "" {
		sudoUser = os.Getenv("DOAS_USER")
		if sudoUser != "" {
			_ = os.Setenv("SUDO_USER", sudoUser)
		}
	}
	if sudoUser != "" {
		if sudoUser == "root" {
			panic("Equilotl must not be run as the root user. Please rerun as normal user. Use sudo or doas to run as root.")
		}

		Log.Debug("Equilotl was run with root privileges, actual user is", sudoUser)
		Log.Debug("Looking up HOME of", sudoUser)

		u, err := lookupUser(sudoUser)
		if err != nil {
			Log.Warn("Failed to lookup HOME", err)
		} else {
			Log.Debug("Actual HOME is", u.HomeDir)
			_ = os.Setenv("HOME", u.HomeDir)
		}
	} else if os.Getuid() == 0 {
		panic("Equilotl was run as root but neither SUDO_USER nor DOAS_USER are set. Please rerun me as a normal user, with sudo/doas, or manually set SUDO_USER to your username")
	}
	Home = os.Getenv("HOME")
	ConfigHome = os.Getenv("XDG_CONFIG_HOME")
	if ConfigHome == "" {
		ConfigHome = path.Join(Home, ".config")
	}

	DiscordDirs = []string{
		"/usr/share",
		"/usr/lib",
		"/usr/lib64",
		"/opt",
		path.Join(Home, "Applications"),
		path.Join(Home, "AppImages"),
		path.Join(Home, ".local/share"),
		path.Join(Home, ".local/bin"),
		path.Join(Home, ".dvm"),
		path.Join(Home, ".config"),
		path.Join(Home, ".var/app"),
		"/var/lib/flatpak/app",
		path.Join(Home, "/.local/share/flatpak/app"),
	}
}

func tryAppDir(p, appDirName string) (string, bool, []int, bool) {
	if !strings.HasPrefix(appDirName, "app-") {
		return "", false, nil, false
	}
	ver := ParseAppVersion(appDirName)
	if ver == nil {
		return "", false, nil, false
	}
	resources := path.Join(p, appDirName, "resources")
	if !ExistsFile(resources) {
		return "", false, nil, false
	}
	dirIsPatched := isResourcesFolderPatched(resources)
	if !dirIsPatched && !isResourcesFolderValid(resources) {
		return "", false, nil, false
	}
	return resources, dirIsPatched, ver, true
}

func ParseDiscordNew(p, branch string, isFlatpak bool) *DiscordInstall {
	entries, err := os.ReadDir(p)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			Log.Warn("Error during readdir "+p+":", err)
		}
		return nil
	}

	isPatched := false
	resourcesPath := ""

	for _, exe := range []string{"Discord", "DiscordPTB", "DiscordCanary"} {
		if target, err := os.Readlink(path.Join(p, exe)); err == nil {
			if r, ip, _, ok := tryAppDir(p, path.Base(path.Dir(target))); ok {
				resourcesPath = r
				isPatched = ip
			}
			break
		}
	}

	if resourcesPath == "" {
		var latestVer []int
		for _, dir := range entries {
			if !dir.IsDir() {
				continue
			}
			r, ip, ver, ok := tryAppDir(p, dir.Name())
			if !ok {
				continue
			}
			if resourcesPath == "" || CompareAppVersion(ver, latestVer) > 0 {
				resourcesPath = r
				isPatched = ip
				latestVer = ver
			}
		}
	}

	if resourcesPath == "" {
		return nil
	}

	if branch == "" {
		branch = GetBranch(p)
	}

	return &DiscordInstall{
		path:          p,
		branch:        branch,
		resourcesPath: resourcesPath,
		isPatched:     isPatched,
		isFlatpak:     isFlatpak,
	}
}

func ParseDiscord(p, _ string) *DiscordInstall {
	name := path.Base(p)

	isFlatpak := strings.Contains(p, "/flatpak/")
	if isFlatpak && strings.HasPrefix(name, "com.discordapp.") {
		discordName := strings.ToLower(name[len("com.discordapp."):])
		if discordName != "discord" { //
			// DiscordCanary -> discord-canary
			discordName = discordName[:7] + "-" + discordName[7:]
		}
		p = path.Join(p, "current/active/files", discordName)
	}

	resources := path.Join(p, "resources")

	isPatched := false

	if isResourcesFolderValid(resources) {
		isPatched = isResourcesFolderPatched(resources)
	} else {
		return nil
	}

	return &DiscordInstall{
		path:          p,
		branch:        GetBranch(name),
		resourcesPath: resources,
		isPatched:     isPatched,
		isFlatpak:     isFlatpak,
	}
}

func FindDiscords() []any {
	var discords []any
	seenDir := make(map[string]bool)
	for _, dir := range DiscordDirs {
		resolvedDir, err := path.EvalSymlinks(dir)
		if err != nil {
			continue
		}
		if seenDir[resolvedDir] {
			continue
		}
		seenDir[resolvedDir] = true

		children, err := os.ReadDir(resolvedDir)
		if err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				Log.Warn("Error during readdir "+resolvedDir+":", err)
			}
			continue
		}

		for _, child := range children {
			name := child.Name()
			if !child.IsDir() || !SliceContains(LinuxDiscordNames, name) {
				continue
			}

			discordDir := path.Join(resolvedDir, name)
			if discord := ParseDiscord(discordDir, ""); discord != nil {
				Log.Debug("Found Discord install at ", discordDir)
				discords = append(discords, discord)
			}
		}
	}

	for _, name := range []string{"discord", "discordcanary", "discordptb"} {
		discordDir := path.Join(ConfigHome, name)
		if !ExistsFile(discordDir) {
			continue
		}
		if discord := findPhoenix(discordDir, GetBranch(name)); discord != nil {
			Log.Debug("Found Discord Phoenix install at ", discordDir)
			discords = append(discords, discord)
		} else if discord := ParseDiscordNew(discordDir, GetBranch(name), false); discord != nil {
			Log.Debug("Found Discord install at ", discordDir)
			discords = append(discords, discord)
		}
	}

	for _, name := range []string{"Discord", "DiscordCanary", "DiscordPTB"} {
		discordDir := path.Join(Home, ".var/app", "com.discordapp."+name, "config/discord")
		if !ExistsFile(discordDir) {
			continue
		}
		if discord := ParseDiscordNew(discordDir, GetBranch(name), true); discord != nil {
			Log.Debug("Found Discord install at ", discordDir)
			discords = append(discords, discord)
		}
	}

	return discords
}

func lookupUser(name string) (*user.User, error) {
	u, err := user.Lookup(name)
	if err == nil {
		return u, nil
	}
	out, gerr := exec.Command("getent", "passwd", name).Output()
	if gerr != nil {
		return nil, err
	}
	line, _, _ := strings.Cut(string(out), "\n")
	f := strings.Split(line, ":")
	if len(f) < 7 {
		return nil, err
	}
	return &user.User{Username: f[0], Uid: f[2], Gid: f[3], Name: f[4], HomeDir: f[5]}, nil
}

func PreparePatch(di *DiscordInstall) {}

// FixOwnership fixes file ownership on Linux
func FixOwnership(p string) error {
	if os.Geteuid() != 0 {
		return nil
	}

	Log.Debug("Fixing Ownership of", p)

	sudoUser := os.Getenv("SUDO_USER")
	if sudoUser == "" {
		panic("SUDO_USER was empty. This point should never be reached")
	}

	Log.Debug("Looking up User", sudoUser)
	u, err := lookupUser(sudoUser)
	if err != nil {
		Log.Error("Lookup failed:", err)
		return err
	}
	Log.Debug("Lookup successful, Uid", u.Uid, "Gid", u.Gid)
	// This conversion is safe because of the GOOS guard above
	uid, _ := strconv.Atoi(u.Uid)
	gid, _ := strconv.Atoi(u.Gid)

	err = path.WalkDir(p, func(path string, d fs.DirEntry, err error) error {
		if err == nil {
			err = os.Chown(path, uid, gid)
			Log.Debug("chown", u.Uid+":"+u.Gid, path+":", Ternary(err == nil, "Success!", "Failed"))
		}
		return err
	})

	if err != nil {
		Log.Error("Failed to fix ownership:", err)
	}
	return err
}

func CheckScuffedInstall() bool {
	return false
}
