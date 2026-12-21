/*
 * SPDX-License-Identifier: GPL-3.0
 * Vencord Installer, a cross platform gui/cli app for installing Vencord
 * Copyright (c) 2023 Vendicated and Vencord contributors
 */

package installer

import (
	"equilotl/buildinfo"
)

const phoenixReleaseUrl = "https://api.github.com/repos/Equicord/Equicord-2/releases/tags/devbuild"
const releaseUrl = "https://api.github.com/repos/Equicord/Equicord/releases/latest"
const releaseUrlFallback = "https://equicord.org/releases/equicord"
const installerReleaseUrl = "https://api.github.com/repos/Equicord/Equilotl/releases/latest"
const installerReleaseUrlFallback = "https://equicord.org/releases/equilotl"

var userAgent = "Equilotl/" + buildinfo.InstallerGitHash + " (https://github.com/Equicord/Equilotl)"
