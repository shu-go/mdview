package main

import (
	_ "embed"

	"gopkg.in/yaml.v3"
)

// build/config.yml is the one place for the product name, version and
// copyright: `wails3 task common:update:build-assets` writes them into the
// platform files (info.json, Info.plist, nsis, nfpm), and About reads them
// from the embedded copy.
//
//go:embed build/config.yml
var buildConfig []byte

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

// About returns the product information from build/config.yml.
func (a *App) About() AboutInfo {
	info, err := parseAbout(buildConfig)
	if err != nil || info.Name == "" {
		return AboutInfo{Name: "mdview", Repository: repositoryURL}
	}
	return info
}
