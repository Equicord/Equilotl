package installer

import (
	"equilotl/installer/phoenix"
	"path"
	"strings"
)

type DiscordInstall struct {
	Path          string // the base path
	Branch        string // canary / stable / ...
	IsPatched     bool
	IsFlatpak     bool
	resourcesPath string // app-{VERSION}/resources
	isOpenAsar    *bool

	relaunchInfo *RunningDiscord
	phoenixExe   string
}

var branches = []string{"canary", "development", "ptb"}

func getBranch(name string) string {
	name = strings.ToLower(name)
	for _, branch := range branches {
		if strings.HasSuffix(name, branch) {
			return branch
		}
	}
	return "stable"
}

func (di *DiscordInstall) IsPhoenix() bool { return di.phoenixExe != "" }

func (di *DiscordInstall) DisplayName() string {
	switch di.Branch {
	case "ptb":
		return "Discord PTB"
	case "canary":
		return "Discord Canary"
	case "dev", "development":
		return "Discord Development"
	default:
		return "Discord"
	}
}

var MacDiscordScanDenied bool

func isResourcesFolderValid(dir string) bool {
	return existsFile(path.Join(dir, "app.asar"))
}

func isResourcesFolderPatched(dir string) bool {
	return existsFile(path.Join(dir, "_app.asar"))
}

func findPhoenix(root, branch string) *DiscordInstall {
	dir, exe := phoenix.Find(root)
	if exe == "" {
		return nil
	}
	return &DiscordInstall{Path: root, Branch: branch, resourcesPath: dir, phoenixExe: exe, IsPatched: phoenix.IsPatched(exe)}
}

func ParseCustomInstalls(dir string) []*DiscordInstall {
	var installs []*DiscordInstall
	if d := findPhoenix(dir, getBranch(dir)); d != nil {
		installs = append(installs, d)
	}
	d := parseDiscord(dir, "")
	if d == nil {
		d = parseDiscordNew(dir, "", strings.Contains(dir, "com.discordapp"))
	}
	if d != nil {
		installs = append(installs, d)
	}
	return installs
}

func FindInstallByPath(installs []*DiscordInstall, dir string, phoenix bool) *DiscordInstall {
	for _, d := range installs {
		if d.Path == dir && d.IsPhoenix() == phoenix {
			return d
		}
	}
	return nil
}

func FindMatchingInstall(list []*DiscordInstall, target *DiscordInstall) *DiscordInstall {
	if target == nil {
		return nil
	}

	if match := FindInstallByPath(list, target.Path, target.IsPhoenix()); match != nil {
		return match
	}

	for _, install := range list {
		if install.IsPhoenix() == target.IsPhoenix() && install.Branch == target.Branch && install.IsFlatpak == target.IsFlatpak {
			return install
		}
	}

	return nil
}
