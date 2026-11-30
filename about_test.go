package main

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestAboutFromConfig(t *testing.T) {
	info, err := parseAbout(buildConfig)
	if err != nil {
		t.Fatal(err)
	}
	if info.Name != "mdview" || info.Version == "" || info.Copyright == "" {
		t.Fatalf("incomplete about info: %+v", info)
	}
}

func TestAppVersion(t *testing.T) {
	old := version
	defer func() { version = old }()
	version = "v1.2.3"
	if got := (&App{}).About().Version; got != "v1.2.3" {
		t.Errorf("About().Version = %q, want the build-time version", got)
	}
	version = ""
	if got := appVersion(); got == "" {
		t.Error("appVersion must not be empty without a build-time version")
	}
}

// The platform files are generated from build/config.yml; this catches a
// version or copyright changed in one place only. Regenerate them with
// `wails3 task common:update:build-assets`.
func TestBuildAssetsMatchConfig(t *testing.T) {
	info, err := parseAbout(buildConfig)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{
		"build/windows/info.json",
		"build/darwin/Info.plist",
		"build/darwin/Info.dev.plist",
		"build/windows/nsis/wails_tools.nsh",
		"build/linux/nfpm/nfpm.yaml",
	} {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		s := string(b)
		if !strings.Contains(s, info.Version) {
			t.Errorf("%s: version %q not found", f, info.Version)
		}
		if !strings.Contains(f, "nfpm") && !strings.Contains(s, info.Copyright) {
			t.Errorf("%s: copyright %q not found", f, info.Copyright)
		}
		if strings.Contains(s, "mdview.exe") && !strings.HasPrefix(f, "build/windows/") {
			t.Errorf("%s: names the binary mdview.exe", f)
		}
	}
}

// LICENSE is written by hand: keep its year in step with the copyright.
func TestLicenseYearMatchesCopyright(t *testing.T) {
	info, err := parseAbout(buildConfig)
	if err != nil {
		t.Fatal(err)
	}
	year := regexp.MustCompile(`\d{4}`).FindString(info.Copyright)
	b, err := os.ReadFile("LICENSE")
	if err != nil {
		t.Fatal(err)
	}
	first, _, _ := strings.Cut(string(b), "\n")
	if year == "" || !strings.Contains(first, year) {
		t.Errorf("LICENSE %q does not carry the copyright year %q", first, year)
	}
}
