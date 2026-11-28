package plan

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/jamesjacobson/tilde/internal/resolve"
)

// ErrChanged is returned (wrapped) when a target changed after planning.
var ErrChanged = errors.New("changed since plan")

// ExecOptions tunes Execute.
type ExecOptions struct {
	Now func() time.Time // for the backup directory name; default time.Now
	// BeforeAction, if set, runs before each change is re-checked. Tests use
	// it to modify the filesystem between planning and execution.
	BeforeAction func(Action)
}

// Result describes a completed (or aborted) execution.
type Result struct {
	Done      []Action // changes carried out, in order
	BackupDir string   // where replaced files were moved; "" if none
}

// Execute carries out exactly the changes in p. Before each change it
// re-checks the target (and source) against what was planned and aborts on any
// difference. It refuses to run a plan that contains errors. After every
// change succeeds it rewrites the manifest.
func Execute(p Plan, opt ExecOptions) (Result, error) {
	if n := p.Count(Error); n > 0 {
		return Result{}, fmt.Errorf("plan has %d error(s)", n)
	}
	if opt.Now == nil {
		opt.Now = time.Now
	}
	ex := executor{plan: p, now: opt.Now}
	for _, a := range p.Actions {
		if !a.IsChange() {
			continue
		}
		if opt.BeforeAction != nil {
			opt.BeforeAction(a)
		}
		if err := ex.recheck(a); err != nil {
			return ex.res, err
		}
		if err := ex.do(a); err != nil {
			return ex.res, fmt.Errorf("%s: %w", TildePath(a.Target, p.Home), err)
		}
		ex.res.Done = append(ex.res.Done, a)
	}
	if err := WriteManifest(p.Home, p.Managed); err != nil {
		return ex.res, fmt.Errorf("writing manifest: %w", err)
	}
	return ex.res, nil
}

type executor struct {
	plan Plan
	now  func() time.Time
	res  Result
}

func (ex *executor) recheck(a Action) error {
	changed := func(p string) error {
		return fmt.Errorf("%w: %s", ErrChanged, TildePath(p, ex.plan.Home))
	}
	cur, _, err := observe(a.Target)
	if err != nil || cur != a.expect {
		return changed(a.Target)
	}
	if a.Kind == Prune {
		return nil
	}
	src, _, err := observe(a.Source)
	if err != nil || src != a.expectSrc {
		return changed(a.Source)
	}
	return nil
}

func (ex *executor) do(a Action) error {
	switch a.Kind {
	case Prune:
		return os.Remove(a.Target)
	case Create:
		if err := os.MkdirAll(filepath.Dir(a.Target), 0o755); err != nil {
			return err
		}
		return ex.deploy(a, false)
	case Relink, Replace:
		return ex.deploy(a, true)
	}
	return fmt.Errorf("unexpected action %v", a.Kind)
}

// deploy puts the source at the target, first moving any existing target to
// the backup directory if backup is set.
func (ex *executor) deploy(a Action, backup bool) error {
	if a.Mode == resolve.Copy {
		// Stage the copy first so a failure never leaves the target missing.
		tmp, err := stageCopy(a.Source, filepath.Dir(a.Target))
		if err != nil {
			return err
		}
		if backup {
			if err := ex.backup(a); err != nil {
				os.Remove(tmp)
				return err
			}
		}
		if err := os.Rename(tmp, a.Target); err != nil {
			os.Remove(tmp)
			return err
		}
		return nil
	}

	var saved string
	if backup {
		if err := ex.backup(a); err != nil {
			return err
		}
		saved = ex.backupPath(a.Rel)
	}
	if err := os.Symlink(a.Source, a.Target); err != nil {
		if saved != "" {
			os.Rename(saved, a.Target) // best effort: put the original back
		}
		return err
	}
	return nil
}

// backup moves the target into this run's backup directory.
func (ex *executor) backup(a Action) error {
	if ex.res.BackupDir == "" {
		dir, err := newBackupDir(ex.plan.Home, ex.now())
		if err != nil {
			return err
		}
		ex.res.BackupDir = dir
	}
	dst := ex.backupPath(a.Rel)
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	if err := os.Rename(a.Target, dst); err != nil {
		return fmt.Errorf("backing up: %w", err)
	}
	return nil
}

func (ex *executor) backupPath(rel string) string {
	return filepath.Join(ex.res.BackupDir, filepath.FromSlash(rel))
}

// newBackupDir creates backup/<timestamp>, adding a suffix if it exists.
func newBackupDir(home string, t time.Time) (string, error) {
	root := BackupRoot(home)
	if err := os.MkdirAll(root, 0o755); err != nil {
		return "", err
	}
	base := filepath.Join(root, t.UTC().Format("20060102T150405Z"))
	for i := 1; ; i++ {
		dir := base
		if i > 1 {
			dir = fmt.Sprintf("%s-%d", base, i)
		}
		err := os.Mkdir(dir, 0o700)
		if err == nil {
			return dir, nil
		}
		if !errors.Is(err, os.ErrExist) {
			return "", err
		}
	}
}

// stageCopy copies src into a temp file in dir with src's permission bits
// and returns the temp file's path.
func stageCopy(src, dir string) (string, error) {
	in, err := os.Open(src)
	if err != nil {
		return "", err
	}
	defer in.Close()
	fi, err := in.Stat()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	out, err := os.CreateTemp(dir, ".tilde-*")
	if err != nil {
		return "", err
	}
	tmp := out.Name()
	_, cerr := io.Copy(out, in)
	err = errors.Join(cerr, out.Close(), os.Chmod(tmp, fi.Mode().Perm()))
	if err != nil {
		os.Remove(tmp)
		return "", err
	}
	return tmp, nil
}
