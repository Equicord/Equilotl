/*
 * SPDX-License-Identifier: GPL-3.0
 * Vencord Installer, a cross platform gui/cli app for installing Vencord
 * Copyright (c) 2023 Vendicated and Vencord contributors
 */

package installer

import (
	"encoding/json"
	"equilotl/installer/phoenix"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	path "path/filepath"
	"regexp"

	"equilotl/log"
)

type githubRelease struct {
	Name    string         `json:"name"`
	TagName string         `json:"tag_name"`
	Assets  []releaseAsset `json:"assets"`
}

type releaseAsset struct {
	Name        string `json:"name"`
	DownloadURL string `json:"browser_download_url"`
	Size        int64  `json:"size"`
}

var releaseData githubRelease

var InstalledHash = "None"
var LatestHash = "Unknown"
var IsDevInstall bool

func getGithubRelease(url, fallbackUrl string) (*githubRelease, error) {
	log.Updates.Debug("Fetching", url)

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		log.Updates.Error("Failed to create request:", err)
		return nil, err
	}

	req.Header.Set("User-Agent", userAgent)

	res, err := httpClient.Do(req)
	if err != nil {
		log.Updates.Error("Failed to send request:", err)
		return nil, err
	}

	defer res.Body.Close()

	if res.StatusCode >= 300 {
		isRateLimitedOrBlocked := res.StatusCode == 401 || res.StatusCode == 403 || res.StatusCode == 429
		triedFallback := url == fallbackUrl

		// GitHub has a very strict 60 req/h rate limit and some (mostly indian) isps block github for some reason.
		// If that is the case, try our fallback at https://equicord.org/releases/project
		if isRateLimitedOrBlocked && !triedFallback {
			log.Updates.Warn("Failed to fetch", url, res.Status, "Trying fallback", fallbackUrl)
			return getGithubRelease(fallbackUrl, fallbackUrl)
		}

		err = errors.New(res.Status)
		log.Updates.Error(url, "returned", err)
		return nil, err
	}

	var data githubRelease

	if err = json.NewDecoder(res.Body).Decode(&data); err != nil {
		log.Updates.Error("Failed to decode GitHub response:", err)
		return nil, err
	}

	return &data, nil
}

func FetchGithubRelease() <-chan error {
	done := make(chan error, 1)
	go func() {
		data, err := getGithubRelease(releaseUrl, releaseUrlFallback)
		if err != nil {
			done <- err
			return
		}

		releaseData = *data

		for _, asset := range data.Assets {
			if asset.Name != "preload.js" {
				continue
			}
			req, err := http.NewRequest(http.MethodGet, asset.DownloadURL, nil)
			if err != nil {
				done <- err
				return
			}
			req.Header.Set("User-Agent", userAgent)
			res, err := httpClient.Do(req)
			if err != nil {
				done <- err
				return
			}
			defer res.Body.Close()
			if res.StatusCode != http.StatusOK {
				done <- errors.New(res.Status)
				return
			}
			b, err := io.ReadAll(io.LimitReader(res.Body, 1024))
			if err != nil {
				done <- err
				return
			}
			if match := buildHash.FindSubmatch(b); match != nil {
				LatestHash = string(match[1])
			}
			break
		}
		log.Updates.Debug("Latest Equicord build:", LatestHash, "Installed:", InstalledHash)
		done <- nil
	}()
	return done
}

func InitGithubDownloader() <-chan error {
	IsDevInstall = os.Getenv("EQUICORD_DEV_INSTALL") == "1"
	log.Updates.Debug("Dev install:", IsDevInstall)
	if IsDevInstall {
		done := make(chan error, 1)
		done <- nil
		return done
	}

	readInstalledHash()
	return FetchGithubRelease()
}

var buildHash = regexp.MustCompile("// Equicord ([a-zA-Z0-9_]+)")

func readInstalledHash() {
	file := patcher
	if info, err := os.Stat(file); err == nil && info.IsDir() {
		file = path.Join(file, "main.js")
	}
	b, err := os.ReadFile(file)
	if err == nil {
		if match := buildHash.FindSubmatch(b); match != nil {
			InstalledHash = string(match[1])
		}
	}
}

func BuildsComplete() bool {
	info, err := os.Stat(patcher)
	return err == nil && info.Mode().IsRegular() && info.Size() > 0
}

func (d *Download) downloadAsset(dir string, release *githubRelease, name string) (string, error) {
	for _, asset := range release.Assets {
		if asset.Name != name {
			continue
		}
		file, err := os.CreateTemp(dir, ".equicord-*")
		if err != nil {
			return "", err
		}
		err = d.fetch(asset.DownloadURL, file, asset.Size)
		if closeErr := file.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			os.Remove(file.Name())
			return "", err
		}
		return file.Name(), nil
	}
	return "", fmt.Errorf("release is missing %s", name)
}

func (d *Download) installLatestBuilds() error {
	tmp, err := d.downloadAsset(path.Dir(patcher), &releaseData, "desktop.asar")
	if err != nil {
		return err
	}
	defer os.Remove(tmp)
	if err = d.beginApply(); err != nil {
		return err
	}
	if err = os.Chmod(tmp, 0644); err != nil {
		return err
	}
	if err = os.Rename(tmp, patcher); err != nil {
		return err
	}
	_ = fixOwnership(patcher)
	InstalledHash = LatestHash
	return nil
}

func (di *DiscordInstall) patchPhoenix(d *Download) error {
	file := os.Getenv("EQUICORD_PHOENIX_LIB")
	if file == "" {
		release, err := getGithubRelease(phoenix.ReleaseURL, phoenix.ReleaseURL)
		if err != nil {
			return DownloadError{err}
		}
		file, err = d.downloadAsset("", release, phoenix.LibName)
		if err != nil {
			return DownloadError{err}
		}
		defer os.Remove(file)
	}
	lib, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	if err = d.beginApply(); err != nil {
		return err
	}
	preparePatch(di)
	if err = phoenix.Install(di.phoenixExe, lib); err != nil {
		return checkSharingViolation(err)
	}
	di.IsPatched = true
	return nil
}
