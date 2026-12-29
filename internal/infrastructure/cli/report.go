package cli

import (
	"errors"
	"io"

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
	"github.com/nemetoncollective/open-agentic-canvas/internal/infrastructure/config"
	"github.com/nemetoncollective/open-agentic-canvas/internal/infrastructure/disk"
)

// Report writes what failed and how to fix it, and returns the exit code.
func Report(to io.Writer, err error) int {
	var usage *usageError
	if errors.As(err, &usage) {
		tell(to, "usage", usage.message, usage.fix)
		return exitUsage
	}
	f := explained(err)
	tell(to, f.Code, f.Message, f.Fix)
	return exitFailed
}

func tell(to io.Writer, heading, message, fix string) {
	text := heading + ": " + message + "\n"
	if fix != "" {
		text += "fix: " + fix + "\n"
	}
	// There is nowhere to report a failure to write an error.
	_, _ = io.WriteString(to, text)
}

func explained(err error) *fault.Error {
	var f *fault.Error
	if errors.As(err, &f) {
		return f
	}
	if refusal, ok := disk.Refusal(err); ok {
		return refusal
	}
	return fault.New(fault.Unavailable, "internal", err.Error(), "Run `oac doctor`. If it finds nothing, this is a failure of oac: please report it")
}

// warnOfBrowser says early what screenshots and checks would say later.
func (a *App) warnOfBrowser(c config.Config) {
	if err := a.Browser(c); err != nil {
		f := explained(err)
		tell(a.Stderr, "warning", f.Message, f.Fix)
	}
}
