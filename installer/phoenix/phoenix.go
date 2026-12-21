package phoenix

import (
	"encoding/json"
	"equilotl/installer/internal/appversion"
	"os"
	path "path/filepath"
	"strings"
)

const ReleaseURL = "https://api.github.com/repos/Equicord/Equicord-2/releases/tags/devbuild"

func ParseApp(dir string) (exe, channel string) {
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
	if _, err := os.Stat(exe); err != nil {
		return "", ""
	}
	return exe, packaging.Channel
}

func Find(root string) (dir, exe string) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return "", ""
	}

	var latestVer []int
	for _, e := range entries {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), "phoenix-") {
			continue
		}
		ver := appversion.Parse(strings.TrimPrefix(e.Name(), "phoenix-"))
		if ver == nil || (exe != "" && appversion.Compare(ver, latestVer) <= 0) {
			continue
		}
		candidate := path.Join(root, e.Name())
		if runtime, _ := ParseApp(candidate); runtime != "" {
			dir, exe = candidate, runtime
			latestVer = ver
		}
	}
	return dir, exe
}
