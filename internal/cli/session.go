package cli

import (
	"fmt"
	"os"

	"github.com/jamesjacobson/tilde/internal/config"
	"github.com/jamesjacobson/tilde/internal/plan"
	"github.com/jamesjacobson/tilde/internal/platform"
	"github.com/jamesjacobson/tilde/internal/resolve"
)

// session is everything a command learns about the repo and $HOME.
type session struct {
	home, repo string
	os, host   string
	cfg        config.Config
	resolved   resolve.Result
}

// load detects the platform, finds the repo and resolves it.
func load(dirFlag string) (*session, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	s := &session{home: home}
	if s.repo, err = platform.RepoDir(dirFlag, home); err != nil {
		return nil, err
	}
	if fi, err := os.Stat(s.repo); err != nil || !fi.IsDir() {
		return nil, fmt.Errorf("no dotfiles repo at %s (run 'tilde init <git-url>', or pass --dir)", plan.TildePath(s.repo, home))
	}
	if s.os, err = platform.OS(); err != nil {
		return nil, err
	}
	if s.host, err = platform.Host(home); err != nil {
		return nil, err
	}
	if s.cfg, err = config.Load(s.repo); err != nil {
		return nil, err
	}
	s.resolved, err = resolve.Resolve(s.repo, home, resolve.Options{
		OS: s.os, Host: s.host, Ignore: s.cfg.Ignore, Copy: s.cfg.Copy,
	})
	if err != nil {
		return nil, err
	}
	return s, nil
}

// plan computes the plan for this session.
func (s *session) plan() (plan.Plan, error) {
	m, err := plan.ReadManifest(s.home)
	if err != nil {
		return plan.Plan{}, fmt.Errorf("reading manifest: %w", err)
	}
	return plan.Compute(plan.Input{Repo: s.repo, Home: s.home, Resolved: s.resolved, Manifest: m}), nil
}

func (s *session) tilde(p string) string { return plan.TildePath(p, s.home) }
