package main

import (
	_ "embed"
	"runtime/debug"

	"gopkg.in/yaml.v3"
)

// build/config.yml is the one place for the product name, file version and
// copyright: `wails3 task common:update:build-assets` writes them into the
// platform files (info.json, Info.plist, nsis, nfpm), and About reads them
// from the embedded copy.
//
//go:embed build/config.yml
var buildConfig []byte

// version is the git tag the binary was built from (`git describe --tags
// --always --dirty`), set by the Taskfile builds with
// -ldflags "-X main.version=...".
var version string

// appVersion is shown in About: the version set at build time, else the one
// the go command derived from git (plain `go build` in the repository),
// else "dev".
func appVersion() string {
	if version != "" {
		return version
	}
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		return bi.Main.Version
	}
	return "dev"
}

const repositoryURL = "https://github.com/shu-go/mdview"

// AboutInfo is shown in Settings > About.
type AboutInfo struct {
	Name        string `json:"name"`
	Version     string `json:"version"`
	Description string `json:"description"`
	Copyright   string `json:"copyright"`
	Repository  string `json:"repository"`
}

func parseAbout(b []byte) (AboutInfo, error) {
	var c struct {
		Info struct {
			ProductName string `yaml:"productName"`
			Description string `yaml:"description"`
			Copyright   string `yaml:"copyright"`
			Version     string `yaml:"version"`
		} `yaml:"info"`
	}
	if err := yaml.Unmarshal(b, &c); err != nil {
		return AboutInfo{}, err
	}
	return AboutInfo{
		Name:        c.Info.ProductName,
		Version:     c.Info.Version,
		Description: c.Info.Description,
		Copyright:   c.Info.Copyright,
		Repository:  repositoryURL,
	}, nil
}

// About returns the product information from build/config.yml, with the
// version of this build (git tag).
func (a *App) About() AboutInfo {
	info, err := parseAbout(buildConfig)
	if err != nil || info.Name == "" {
		info = AboutInfo{Name: "mdview", Repository: repositoryURL}
	}
	info.Version = appVersion()
	return info
}
