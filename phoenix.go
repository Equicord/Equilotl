package main

import (
	"encoding/json"
	"os"
	path "path/filepath"
	"regexp"
	"strings"
)

func parsePhoenixApp(dir string) (exe, channel string) {
	b, err := os.ReadFile(path.Join(dir, "discord-packaging.json"))
	if err != nil {
		return "", ""
	}
	var packaging struct {
		Channel           string `json:"channel"`
		RuntimeExecutable string `json:"runtime_executable"`
	}
	if json.Unmarshal(b, &packaging) != nil || packaging.RuntimeExecutable == "" {
		return "", ""
	}
	exe = path.Join(dir, packaging.RuntimeExecutable)
	if strings.HasSuffix(exe, ".app") {
		exe = path.Join(exe, "Contents", "MacOS", strings.TrimSuffix(path.Base(exe), ".app"))
	}
	if !ExistsFile(exe) {
		return "", ""
	}
	return exe, packaging.Channel
}

func findPhoenix(root, branch string) *DiscordInstall {
	settings, err := os.ReadFile(path.Join(root, "launcher_settings.toml"))
	if err != nil || !regexp.MustCompile(`(?m)^\s*distribution\s*=\s*"phoenix"`).Match(settings) {
		return nil
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil
	}

	var install *DiscordInstall
	var latestVer []int
	for _, e := range entries {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), "phoenix-") {
			continue
		}
		ver := ParseAppVersion(strings.TrimPrefix(e.Name(), "phoenix-"))
		if ver == nil || (install != nil && CompareAppVersion(ver, latestVer) <= 0) {
			continue
		}
		dir := path.Join(root, e.Name())
		if exe, _ := parsePhoenixApp(dir); exe != "" {
			install = &DiscordInstall{
				path:          root,
				branch:        branch,
				resourcesPath: dir,
				phoenixExe:    exe,
				isPatched:     isPhoenixPatched(exe),
			}
			latestVer = ver
		}
	}
	return install
}
