package manager

import (
	"cmp"
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"time"

	"github.com/tozapid/runpier/internal/config"
	"github.com/tozapid/runpier/internal/engine"
	"github.com/tozapid/runpier/internal/forge"
	"github.com/tozapid/runpier/internal/i18n"
)

// imageState tells when an image was updated. Updates work in the background:
// a build takes minutes, and the runners have to be served meanwhile.
type imageState struct {
	updated time.Time
	source  string // checksum of the Dockerfile that was built
	retryAt time.Time
	err     error  // of the last attempt, if there is no image at all
	doing   string // text for the user while an update is in progress
	full    bool   // build from scratch, asked by the user
}

// checksum is empty for an image that is not built here.
func checksum(image string) string {
	if !config.IsDockerfile(image) {
		return ""
	}
	b, _ := os.ReadFile(image) // the build reports the error
	return fmt.Sprintf("%x", sha256.Sum256(b))
}

// localName is the name of the image in the engine.
func localName(image string) string {
	if config.IsDockerfile(image) {
		return engine.BuiltImage(image)
	}
	return image
}

// imagesOf returns the images to keep ready for a target. The last one is what
// its runners start with. Images of GitLab jobs are pulled by GitLab Runner.
func imagesOf(cfg config.Config, t config.Target) []string {
	switch {
	case forge.IsGitLab(t.Name) && config.IsDockerfile(t.Image):
		return []string{t.Image, engine.GitLabImage}
	case forge.IsGitLab(t.Name):
		return []string{engine.GitLabImage}
	case t.Image != "":
		return []string{t.Image}
	}
	return []string{cfg.Image}
}

// prepareImages returns the image for engine.Spec, or an empty string while
// something is being prepared for the first time.
func (m *Manager) prepareImages(ctx context.Context, e env, t config.Target) (string, error) {
	var name string
	for _, image := range imagesOf(e.cfg, t) {
		var err error
		if name, err = m.ensureImage(ctx, e.eng, image); err != nil || name == "" {
			return "", err
		}
	}
	if forge.IsGitLab(t.Name) {
		return localName(cmp.Or(t.Image, config.GitLabJobImage)), nil
	}
	return name, nil
}

// imageState must be called with m.mu held.
func (m *Manager) imageState(image string) *imageState {
	s := m.images[image]
	if s == nil {
		s = &imageState{}
		m.images[image] = s
	}
	return s
}

// activity must be called with m.mu held.
func (m *Manager) activity() string {
	for _, s := range m.images {
		if s.doing != "" {
			return s.doing
		}
	}
	return ""
}

// refreshImages updates the images that are due, before a job needs them.
func (m *Manager) refreshImages(cfg config.Config, eng Engine) {
	for _, t := range cfg.Targets {
		if t.Warm+t.Cold > 0 {
			for _, image := range imagesOf(cfg, t) {
				m.updateImage(eng, image, false)
			}
		}
	}
}

// UpdateImages pulls the images again and builds the own ones from scratch.
func (m *Manager) UpdateImages() {
	m.mu.Lock()
	for _, t := range m.cfg.Targets {
		for _, image := range imagesOf(m.cfg, t) {
			s := m.imageState(image)
			s.updated, s.retryAt, s.full = time.Time{}, time.Time{}, true
		}
	}
	m.mu.Unlock()
	m.Wake()
}

// updateImage starts an update if it is due. missing means that there is no
// local copy.
func (m *Manager) updateImage(eng Engine, image string, missing bool) imageState {
	source := checksum(image)
	m.mu.Lock()
	s := m.imageState(image)
	now := time.Now()
	changed := source != s.source
	due := missing || changed || now.Sub(s.updated) >= pullEvery
	if s.doing != "" || !due || (!changed && now.Before(s.retryAt)) {
		defer m.mu.Unlock()
		return *s
	}
	if config.IsDockerfile(image) {
		s.doing = i18n.F("Building image %s", image)
	} else {
		s.doing = i18n.F("Pulling image %s", image)
	}
	full, ctx, res := s.full, m.background, *s
	s.full, s.source = false, source
	m.mu.Unlock()

	m.publish()
	go m.makeImage(ctx, eng, image, full, s)
	return res
}

// makeImage pulls or builds the image and keeps the result in s.
func (m *Manager) makeImage(ctx context.Context, eng Engine, image string, full bool, s *imageState) {
	own := config.IsDockerfile(image)
	var err error
	if own {
		err = eng.Build(ctx, image, full)
	} else {
		err = eng.Pull(ctx, image)
	}
	if ctx.Err() != nil {
		return
	}
	has := err == nil || eng.HasImage(ctx, localName(image))
	m.mu.Lock()
	s.doing, s.err = "", nil
	if has {
		s.updated = time.Now()
	} else {
		s.err, s.retryAt = err, time.Now().Add(imageRetry)
	}
	m.mu.Unlock()
	switch {
	case own && err == nil:
		m.info(i18n.F("Image %s is built", image))
	case own && has:
		m.event(true, true, i18n.F("The image was not built, using the previous one: %v", err))
	case has && err != nil:
		// Normal for an image that was built on this computer.
		m.info(i18n.F("The image was not updated, using the local copy: %v", err))
	}
	m.publish()
	m.Wake()
}

// ensureImage returns the name of a local image, or an empty string while it is
// being prepared for the first time.
func (m *Manager) ensureImage(ctx context.Context, eng Engine, image string) (string, error) {
	if name := localName(image); eng.HasImage(ctx, name) {
		return name, nil
	}
	return "", m.updateImage(eng, image, true).err
}
