/*
 * SPDX-License-Identifier: GPL-3.0
 * Vencord Installer, a cross platform gui/cli app for installing Vencord
 * Copyright (c) 2023 Vendicated and Vencord contributors
 */

package installer

import (
	"equilotl/installer/internal/appversion"
	"equilotl/log"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"os/user"
	path "path/filepath"
	"slices"
	"strconv"
	"strings"
)

var linuxDiscordNames = []string{
	"Discord",
	"DiscordPTB",
	"DiscordCanary",
	"DiscordDevelopment",
	"discord",
	"discordptb",
	"discordcanary",
	"discorddevelopment",
	"discord-ptb",
	"discord-canary",
	"discord-development",
	// Flatpak
	"com.discordapp.Discord",
	"com.discordapp.DiscordPTB",
	"com.discordapp.DiscordCanary",
	"com.discordapp.DiscordDevelopment",
}

var (
	home        string
	configHome  string
	discordDirs []string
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

		log.Scan.Debug("Equilotl was run with root privileges, actual user is", sudoUser)
		log.Scan.Debug("Looking up HOME of", sudoUser)

		u, err := lookupUser(sudoUser)
		if err != nil {
			log.Scan.Warn("Failed to lookup HOME", err)
		} else {
			log.Scan.Debug("Actual HOME is", u.HomeDir)
			_ = os.Setenv("HOME", u.HomeDir)
		}
	} else if os.Getuid() == 0 {
		panic("Equilotl was run as root but neither SUDO_USER nor DOAS_USER are set. Please rerun me as a normal user, with sudo/doas, or manually set SUDO_USER to your username")
	}
	home = os.Getenv("HOME")
	configHome = os.Getenv("XDG_CONFIG_HOME")
	if configHome == "" {
		configHome = path.Join(home, ".config")
	}

	discordDirs = []string{
		"/usr/share",
		"/usr/lib",
		"/usr/lib64",
		"/opt",
		path.Join(home, "Applications"),
		path.Join(home, "AppImages"),
		path.Join(home, ".local/share"),
		path.Join(home, ".local/bin"),
		path.Join(home, ".dvm"),
		path.Join(home, ".config"),
		path.Join(home, ".var/app"),
		"/var/lib/flatpak/app",
		path.Join(home, "/.local/share/flatpak/app"),
	}
}

func tryAppDir(p, appDirName string) (string, bool, []int, bool) {
	if !strings.HasPrefix(appDirName, "app-") {
		return "", false, nil, false
	}
	ver := appversion.Parse(appDirName)
	if ver == nil {
		return "", false, nil, false
	}
	resources := path.Join(p, appDirName, "resources")
	if !existsFile(resources) {
		return "", false, nil, false
	}
	dirIsPatched := isResourcesFolderPatched(resources)
	if !dirIsPatched && !isResourcesFolderValid(resources) {
		return "", false, nil, false
	}
	return resources, dirIsPatched, ver, true
}

func parseDiscordNew(p, branch string, isFlatpak bool) *DiscordInstall {
	entries, err := os.ReadDir(p)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			log.Scan.Warn("Error during readdir "+p+":", err)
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
			if resourcesPath == "" || appversion.Compare(ver, latestVer) > 0 {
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
		branch = getBranch(p)
	}

	return &DiscordInstall{
		Path:          p,
		Branch:        branch,
		resourcesPath: resourcesPath,
		IsPatched:     isPatched,
		IsFlatpak:     isFlatpak,
	}
}

func parseDiscord(p, _ string) *DiscordInstall {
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
		Path:          p,
		Branch:        getBranch(name),
		resourcesPath: resources,
		IsPatched:     isPatched,
		IsFlatpak:     isFlatpak,
	}
}

func FindDiscords() []*DiscordInstall {
	var discords []*DiscordInstall
	seenDir := make(map[string]bool)
	for _, dir := range discordDirs {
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
				log.Scan.Warn("Error during readdir "+resolvedDir+":", err)
			}
			continue
		}

		for _, child := range children {
			name := child.Name()
			if !child.IsDir() || !slices.Contains(linuxDiscordNames, name) {
				continue
			}

			discordDir := path.Join(resolvedDir, name)
			if discord := parseDiscord(discordDir, ""); discord != nil {
				log.Scan.Debug("Found Discord install at ", discordDir)
				discords = append(discords, discord)
			}
		}
	}

	for _, name := range []string{"discord", "discordcanary", "discordptb"} {
		discordDir := path.Join(configHome, name)
		if !existsFile(discordDir) {
			continue
		}
		if discord := findPhoenix(discordDir, getBranch(name)); discord != nil {
			log.Scan.Debug("Found Discord Phoenix install at ", discordDir)
			discords = append(discords, discord)
		} else if discord := parseDiscordNew(discordDir, getBranch(name), false); discord != nil {
			log.Scan.Debug("Found Discord install at ", discordDir)
			discords = append(discords, discord)
		}
	}

	for _, name := range []string{"Discord", "DiscordCanary", "DiscordPTB"} {
		discordDir := path.Join(home, ".var/app", "com.discordapp."+name, "config/discord")
		if !existsFile(discordDir) {
			continue
		}
		if discord := parseDiscordNew(discordDir, getBranch(name), true); discord != nil {
			log.Scan.Debug("Found Discord install at ", discordDir)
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

func preparePatch(di *DiscordInstall) {}

// fixOwnership fixes file ownership on Linux
func fixOwnership(p string) error {
	if os.Geteuid() != 0 {
		return nil
	}

	log.Scan.Debug("Fixing Ownership of", p)

	sudoUser := os.Getenv("SUDO_USER")
	if sudoUser == "" {
		panic("SUDO_USER was empty. This point should never be reached")
	}

	log.Scan.Debug("Looking up User", sudoUser)
	u, err := lookupUser(sudoUser)
	if err != nil {
		log.Scan.Error("Lookup failed:", err)
		return err
	}
	log.Scan.Debug("Lookup successful, Uid", u.Uid, "Gid", u.Gid)
	// This conversion is safe because of the GOOS guard above
	uid, _ := strconv.Atoi(u.Uid)
	gid, _ := strconv.Atoi(u.Gid)

	err = path.WalkDir(p, func(path string, d fs.DirEntry, err error) error {
		if err == nil {
			err = os.Chown(path, uid, gid)
			log.Scan.Debug("chown", u.Uid+":"+u.Gid, path+":", ternary(err == nil, "Success!", "Failed"))
		}
		return err
	})

	if err != nil {
		log.Scan.Error("Failed to fix ownership:", err)
	}
	return err
}

func CheckScuffedInstall() bool {
	return false
}
