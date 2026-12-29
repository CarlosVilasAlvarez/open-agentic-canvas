package cli

import (
	"context"
	"errors"
	"runtime"

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
	"github.com/nemetoncollective/open-agentic-canvas/internal/infrastructure/config"
)

// doctor uses each thing that oac depends on, and says how to repair what fails.
func (a *App) doctor(ctx context.Context, c command) error {
	checks := []struct {
		name string
		try  func(context.Context, config.Config) (string, error)
	}{{"browser", a.TryBrowser}, {"canvas", a.tryCanvas}}
	lines := "ok: oac " + a.Version + " on " + runtime.GOOS + "/" + runtime.GOARCH + "\n"
	failed := 0
	for _, check := range checks {
		found, err := check.try(ctx, c.config)
		if err == nil {
			lines += "ok: " + check.name + ", " + found + "\n"
			continue
		}
		failed++
		f := explained(err)
		lines += "problem: " + check.name + ", " + f.Message + "\n  fix: " + f.Fix + "\n"
	}
	if err := a.print(lines); err != nil || failed == 0 {
		return err
	}
	return fault.Newf(fault.Unavailable, "doctor.found", "%d of %d checks failed", failed, len(checks)).
		WithFix("Do what each fix says, then run `oac doctor` again")
}

// tryCanvas starts the server like any other command. Having no project yet is not a problem.
func (a *App) tryCanvas(ctx context.Context, c config.Config) (string, error) {
	info, err := a.Connect(c).Ensure(ctx)
	var f *fault.Error
	if errors.As(err, &f) && f.Code == config.CodeNoProject {
		return "none here yet: run `oac init` in the folder of your project", nil
	}
	if err != nil {
		return "", err
	}
	return "at " + info.URL() + "/", nil
}
