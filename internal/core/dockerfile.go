package core

import (
	"cmp"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/tozapid/runpier/internal/config"
	"github.com/tozapid/runpier/internal/forge"
	"github.com/tozapid/runpier/internal/i18n"
)

// CommonImage is used in place of the name of a target for a Dockerfile, and
// cannot be one.
const CommonImage = "common image"

const dockerfileTemplate = `FROM ` + config.DefaultImage + `
USER root
RUN apt-get update \
 && apt-get install -y --no-install-recommends jq unzip \
 && rm -rf /var/lib/apt/lists/*
USER runner
`

var (
	fromRe   = regexp.MustCompile(`(?im)^\s*FROM\s+\S`)
	unsafeRe = regexp.MustCompile(`[^a-z0-9.-]+`) // for a file name
)

func (a *App) imagesDir() string { return filepath.Join(filepath.Dir(a.cfgPath), "images") }

// DockerfilePath is the place of a Dockerfile written in the application. It has
// its own directory, which is the build context.
func (a *App) DockerfilePath(target string) string {
	key := strings.ToLower(target)
	readable := strings.Trim(unsafeRe.ReplaceAllString(key, "-"), ".-")
	return filepath.Join(a.imagesDir(), fmt.Sprintf("%s-%.3x", readable, sha256.Sum256([]byte(key))), "Dockerfile")
}

// IsOwnDockerfile tells a Dockerfile written in the application from a file of
// the user.
func (a *App) IsOwnDockerfile(image string) bool {
	return config.IsDockerfile(image) && strings.HasPrefix(image, a.imagesDir()+string(filepath.Separator))
}

// DockerfileTemplate is the text to start with, for the image used so far.
func DockerfileTemplate(target, image string) string {
	if config.IsDockerfile(image) {
		if b, err := os.ReadFile(image); err == nil {
			return string(b)
		}
		image = ""
	}
	if forge.IsGitLab(target) {
		return "FROM " + cmp.Or(image, config.GitLabJobImage) + "\nRUN apk add --no-cache bash git jq\n"
	}
	if image == "" {
		return dockerfileTemplate
	}
	return strings.Replace(dockerfileTemplate, config.DefaultImage, image, 1)
}

// CheckDockerfile finds only the most obvious mistake, the engine finds others.
func CheckDockerfile(text string) error {
	if !fromRe.MatchString(text) {
		return errors.New(i18n.T("the Dockerfile needs a FROM line"))
	}
	return nil
}

// WriteDockerfile creates the directory too.
func WriteDockerfile(path, text string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(strings.TrimRight(text, "\n")+"\n"), 0o600)
}
