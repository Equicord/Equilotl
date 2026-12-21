package installer

import (
	"encoding/json"
	"os"
	path "path/filepath"
	"strconv"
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
	if !existsFile(exe) {
		return "", ""
	}
	return exe, packaging.Channel
}

func findPhoenix(root, branch string) *DiscordInstall {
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
				Path:          root,
				Branch:        branch,
				resourcesPath: dir,
				phoenixExe:    exe,
				IsPatched:     isPhoenixPatched(exe),
			}
			latestVer = ver
		}
	}
	return install
}

func ParseAppVersion(name string) []int {
	parts := strings.Split(strings.TrimPrefix(name, "app-"), ".")
	out := make([]int, len(parts))
	for i, s := range parts {
		n, err := strconv.Atoi(s)
		if err != nil {
			return nil
		}
		out[i] = n
	}
	return out
}

func CompareAppVersion(a, b []int) int {
	for i := 0; i < len(a) || i < len(b); i++ {
		var x, y int
		if i < len(a) {
			x = a[i]
		}
		if i < len(b) {
			y = b[i]
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}
