package config

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// CI takes its Go version from go.mod (tests, linter, govulncheck), so the
// images must build with the same one. Dependabot bumps only the Dockerfiles.
func TestDockerfilesUseTheGoModToolchain(t *testing.T) {
	mod, err := os.ReadFile("../../go.mod")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^toolchain go(\S+)$`).FindSubmatch(mod)
	if m == nil {
		t.Fatal("go.mod has no toolchain line")
	}
	want := string(m[1])

	files, err := filepath.Glob("../../Dockerfile*")
	if err != nil || len(files) == 0 {
		t.Fatalf("no Dockerfiles found (%v)", err)
	}
	tag := regexp.MustCompile(`(?m)^FROM .*\bgolang:([0-9.]+)`)
	for _, file := range files {
		body, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		found := tag.FindAllSubmatch(body, -1)
		if len(found) == 0 {
			t.Errorf("%s: no golang:<version> base image", filepath.Base(file))
		}
		for _, f := range found {
			if got := string(f[1]); got != want {
				t.Errorf("%s builds with golang %s but go.mod's toolchain is go%s: change them together",
					filepath.Base(file), got, want)
			}
		}
	}
}
