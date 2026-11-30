// Command stampversion copies the build files that carry the product version
// into a separate directory, with the version taken from build/config.yml
// replaced by the one of this build (from the git tag, see Taskfile.yml).
// The build tasks read the copies, so the files in the repository stay as
// they are and the working tree is not changed by a build.
//
//	go run ./tools/stampversion -version 1.7.1 -build build -out build/.stamped
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"

	"gopkg.in/yaml.v3"
)

// files that carry the version, relative to the build directory
var files = []string{
	"config.yml",
	"windows/info.json",
	"darwin/Info.plist",
	"darwin/Info.dev.plist",
	"linux/nfpm/nfpm.yaml",
}

var numeric = regexp.MustCompile(`^\d+\.\d+\.\d+$`)

func main() {
	version := flag.String("version", "", "version to write (x.y.z); empty or invalid keeps the one in config.yml")
	buildDir := flag.String("build", "build", "build directory")
	outDir := flag.String("out", "build/.stamped", "output directory")
	flag.Parse()
	if err := run(*version, *buildDir, *outDir); err != nil {
		fmt.Fprintln(os.Stderr, "stampversion:", err)
		os.Exit(1)
	}
}

func run(version, buildDir, outDir string) error {
	cfg, err := os.ReadFile(filepath.Join(buildDir, "config.yml"))
	if err != nil {
		return err
	}
	var c struct {
		Info struct {
			Version string `yaml:"version"`
		} `yaml:"info"`
	}
	if err := yaml.Unmarshal(cfg, &c); err != nil {
		return err
	}
	from := c.Info.Version
	to := version
	if !numeric.MatchString(to) {
		fmt.Fprintf(os.Stderr, "stampversion: no x.y.z version (%q), keeping %s\n", version, from)
		to = from
	}
	for _, f := range files {
		b, err := os.ReadFile(filepath.Join(buildDir, f))
		if err != nil {
			return err
		}
		dst := filepath.Join(outDir, f)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(dst, []byte(replaceVersion(string(b), from, to)), 0o644); err != nil {
			return err
		}
	}
	fmt.Printf("stampversion: %s -> %s in %s\n", from, to, outDir)
	return nil
}

// replaceVersion replaces whole occurrences of from: not part of a longer
// version or number such as 10.1.0 or 0.1.0.0.
func replaceVersion(s, from, to string) string {
	if from == "" || from == to {
		return s
	}
	isPart := func(c byte) bool { return c == '.' || (c >= '0' && c <= '9') }
	var out []byte
	for i := 0; i < len(s); {
		if len(s)-i >= len(from) && s[i:i+len(from)] == from &&
			(i == 0 || !isPart(s[i-1])) &&
			(i+len(from) == len(s) || !isPart(s[i+len(from)])) {
			out = append(out, to...)
			i += len(from)
			continue
		}
		out = append(out, s[i])
		i++
	}
	return string(out)
}
