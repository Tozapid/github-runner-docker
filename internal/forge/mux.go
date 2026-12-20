package forge

import (
	"context"
	"errors"

	"github.com/tozapid/runpier/internal/i18n"
)

// Mux sends requests to the service that has the repository. A service is nil
// when the user is not signed in to it.
type Mux struct {
	GitHub GitHub
	GitLab Service
}

// Empty means that the user is not signed in anywhere.
func (m Mux) Empty() bool { return m.GitHub == nil && m.GitLab == nil }

func (m Mux) of(target string) (Service, error) {
	if IsGitLab(target) {
		if m.GitLab == nil {
			return nil, errors.New(i18n.T("sign in to GitLab in the settings"))
		}
		return m.GitLab, nil
	}
	if m.GitHub == nil {
		return nil, errors.New(i18n.T("sign in to GitHub in the settings"))
	}
	return m.GitHub, nil
}

func (m Mux) UserRepos(ctx context.Context) ([]Repo, error) {
	if _, err := m.of(""); err != nil {
		return nil, err
	}
	return m.GitHub.UserRepos(ctx)
}

func (m Mux) Repos(ctx context.Context, target string, limit int) ([]string, error) {
	s, err := m.of(target)
	if err != nil {
		return nil, err
	}
	return s.Repos(ctx, target, limit)
}

func (m Mux) Scan(ctx context.Context, repo string) ([]Run, []Job, error) {
	s, err := m.of(repo)
	if err != nil {
		return nil, nil, err
	}
	return s.Scan(ctx, repo)
}

func (m Mux) Jobs(ctx context.Context, repo string, run int64) ([]Job, error) {
	s, err := m.of(repo)
	if err != nil {
		return nil, err
	}
	return s.Jobs(ctx, repo, run)
}

func (m Mux) Log(ctx context.Context, repo string, job int64) (string, error) {
	s, err := m.of(repo)
	if err != nil {
		return "", err
	}
	return s.Log(ctx, repo, job)
}

func (m Mux) Rerun(ctx context.Context, repo string, run int64, failedOnly bool) error {
	s, err := m.of(repo)
	if err != nil {
		return err
	}
	return s.Rerun(ctx, repo, run, failedOnly)
}

func (m Mux) Cancel(ctx context.Context, repo string, run int64) error {
	s, err := m.of(repo)
	if err != nil {
		return err
	}
	return s.Cancel(ctx, repo, run)
}

func (m Mux) Runners(ctx context.Context, target string) ([]Runner, error) {
	s, err := m.of(target)
	if err != nil {
		return nil, err
	}
	return s.Runners(ctx, target)
}

func (m Mux) CreateRunner(ctx context.Context, target, name string, labels []string) (int64, string, error) {
	s, err := m.of(target)
	if err != nil {
		return 0, "", err
	}
	return s.CreateRunner(ctx, target, name, labels)
}

func (m Mux) DeleteRunner(ctx context.Context, target string, id int64, force bool) error {
	s, err := m.of(target)
	if err != nil {
		return err
	}
	return s.DeleteRunner(ctx, target, id, force)
}
