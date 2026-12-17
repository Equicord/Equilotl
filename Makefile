.PHONY: all clean build test help

PLATFORM 	?= $(shell go env GOOS)
ARCH		?= $(shell go env GOARCH)

VERSION 	?= $(shell git describe --tags --abbrev=0)
HASH 		:= $(shell git rev-parse --short HEAD | xargs)

# "Developer ID Application: <name> (<team-id>)" or "-"
IDENTITY 	?= -

GUI 		?= 0
DMG 		?= 0

LDFLAGS 	?= -s -w -X 'equilotl/buildinfo.InstallerGitHash=$(shell git rev-parse HEAD)' -X 'equilotl/buildinfo.InstallerTag=$(VERSION)'
TAGS    	?= static
CGO 		:= 0
POSTFIX 	:=
WINARCH 	:=

ifeq ($(PLATFORM),windows)
ifeq ($(ARCH),arm64)
WINARCH 	:= -arm64
endif # ARCH
ifeq ($(GUI),0)
LDFLAGS 	+= -extldflags=-static
else
LDFLAGS 	+= -H=windowsgui -extldflags=-static
endif # GUI
endif # PLATFORM

ifeq ($(GUI),0)
TAGS 		+= cli
POSTFIX 	:= Cli
else
CGO 		:= 1
endif # GUI

# macOS specific
MACOS_ARCHS := $(ARCH)
ifeq ($(ARCH),universal)
MACOS_ARCHS := amd64 arm64
endif

all: build

build:
	mkdir -p build

ifeq ($(PLATFORM),darwin)
	for arch in $(MACOS_ARCHS); do \
		MACOSX_DEPLOYMENT_TARGET=10.13 \
		CGO_ENABLED=$(CGO) \
		GOOS=$(PLATFORM) \
		GOARCH=$$arch \
		go build \
			-v \
			-tags "$(TAGS)" \
			-ldflags "$(LDFLAGS)" \
			-o build/installer-$$arch; \
	done
ifeq ($(ARCH),universal)
	lipo -create \
		build/installer-amd64 \
		build/installer-arm64 \
		-output build/installer-universal
	rm build/installer-amd64 build/installer-arm64
endif # ARCH
ifeq ($(GUI),1)
	rm -rf build/Equilotl.app
	cp -R macos/Equilotl.app build/Equilotl.app
	/usr/libexec/PlistBuddy -c "Set :CFBundleShortVersionString $(VERSION)" build/Equilotl.app/Contents/Info.plist
	/usr/libexec/PlistBuddy -c "Set :CFBundleVersion $(HASH)" build/Equilotl.app/Contents/Info.plist
ifeq ($(ARCH),universal)
	mv build/installer-universal build/Equilotl.app/Contents/MacOS/Equilotl
else
	mv build/installer-$(ARCH) build/Equilotl.app/Contents/MacOS/Equilotl
endif # ARCH
	codesign --deep --force --options runtime --sign "$(IDENTITY)" build/Equilotl.app
ifeq ($(DMG),1)
ifeq ($(shell command -v create-dmg 2>/dev/null),)
	$(error create-dmg is not installed)
endif
	rm -f build/Equilotl.dmg
	create-dmg \
		--volname "Equilotl" \
		--volicon macos/icon.icns \
		--background "macos/background.png" \
		--window-pos 200 120 \
		--window-size 510 340 \
		--icon-size 100 \
		--icon Equilotl.app 160 155 \
		--hide-extension Equilotl.app \
		--app-drop-link 350 155 \
		build/Equilotl.dmg \
		build/Equilotl.app
endif # DMG
else # GUI
	mv build/installer-$(ARCH) build/EquilotlCli-$(PLATFORM)
endif # GUI

else ifeq ($(PLATFORM),windows) # PLATFORM
	export GOROOT=/mingw64/lib/go
	export GOPATH=/mingw64

	go-winres make --arch $(ARCH) --product-version "git-tag"
	CGO_ENABLED=$(CGO) GOOS=$(PLATFORM) GOARCH=$(ARCH) \
		go build -v -tags "$(TAGS)" \
		-ldflags "$(LDFLAGS)" \
		-o build/Equilotl$(POSTFIX)$(WINARCH).exe

else # PLATFORM
	CGO_ENABLED=$(CGO) GOOS=$(PLATFORM) GOARCH=$(ARCH) go build \
		-v \
		-tags "$(TAGS)" \
		-ldflags "$(LDFLAGS)" \
		-o build/Equilotl$(POSTFIX)-$(PLATFORM)
	chmod +x build/Equilotl$(POSTFIX)-$(PLATFORM)
endif

GO_FILE_TEMPLATE := $(foreach group,GoFiles CgoFiles,\
	{{range .$(group)}}"{{$$.Dir}}/{{.}}" {{end}})

test: SHELL := bash
test: .SHELLFLAGS := -o pipefail -c
test: export CGO_ENABLED := $(CGO)
test: export GOOS := $(PLATFORM)
test: export GOARCH := $(ARCH)
test: export GOFLAGS := $(GOFLAGS) "-tags=$(TAGS)"
test:
	@go vet ./...
	@go list -f '$(GO_FILE_TEMPLATE)' ./... | \
		xargs gopls check -severity=hint | \
		sed "s|^$$PWD/||"

clean:
	rm -rf build

help:
	@printf '%s\n' \
		'Usage: make <target> [OPTIONS]' \
		'' \
		'Targets:' \
		'  help     Show this help page' \
		'  build    Build the project (default)' \
		'  test     Run go vet and gopls checks (including hints)' \
		'  clean    Remove build artifacts' \
		'' \
		'Options:' \
		'  GUI=1       Build with GUI support' \
		'  DMG=1       Build DMG for macOS' \
		'  PLATFORM=<os>    Target platform (darwin, windows, linux)' \
		'  ARCH=<arch>      Target architecture (amd64, arm64, 386, universal (macOS only))' \
		'  CC=<cc> CXX=<c++>  C/C++ compilers, for a GUI build that cross-compiles' \
		'                     (e.g. aarch64-w64-mingw32-clang for a Windows ARM64 GUI)' \
		'  IDENTITY=<id>    Code signing identity for macOS (default: -)' \
		'  VERSION=<ver>    Version string (default: latest git tag)' \
		'' \
		'Examples:' \
		'  make clean' \
		'  make PLATFORM=universal GUI=1' \
		'  make PLATFORM=linux ARCH=amd64' \
		'  make PLATFORM=windows ARCH=arm64' \
		'  make GUI=1 VERSION="1.0.0"'
