//go:build integration

package delivering_test

import (
	"io/fs"
	"os"
	"strings"
	"testing"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/delivering"
	"github.com/nemetoncollective/open-agentic-canvas/internal/application/ports"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
)

// bakery is the design of the example, as files of a project.
func bakery(t *testing.T) map[string]string {
	t.Helper()
	files := map[string]string{}
	example := os.DirFS("../../../examples/bakery")
	err := fs.WalkDir(example, "design", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || strings.HasPrefix(name, "design/.oac/") {
			return err
		}
		data, err := fs.ReadFile(example, name)
		files[name] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// look waits, inside the page, for what the player shows to be so.
const look = `const until = async (what) => {
	for (let i = 0; i < 800; i++) {
		if (what()) return true;
		await new Promise((done) => setTimeout(done, 50));
	}
	throw new Error('never: ' + what + ' | ' + document.body.dataset.mode + ' | ' + document.getElementById('caption').textContent);
};
const front = () => [...document.querySelectorAll('.screen:not(.waiting):not(.resting) iframe')].at(-1);
const shows = (title) => front()?.title === title && document.querySelectorAll('.screen.waiting').length === 0;`

// played opens an exported file from disk, does what the script says and fails on any problem of
// the page: a request that fails or is refused is one of them.
func played(t *testing.T, h *harness, file, script string) {
	t.Helper()
	page, err := h.browser.Open(h.context(), ports.PageSpec{URL: "file://" + h.root + "/" + file, Width: 1280, Height: 800})
	if err != nil {
		t.Fatal(err)
	}
	defer page.Close()
	var failure string
	err = page.Evaluate(h.context(), "(async () => {"+look+script+
		"\nreturn performance.getEntriesByType('resource').map((r) => r.name).filter((n) => !n.startsWith('data:')).join(' ')})()", &failure)
	if err != nil {
		t.Fatal(err)
	}
	if failure != "" {
		t.Error("the file asked for", failure)
	}
	if problems := page.Problems(); len(problems) > 0 {
		t.Error(problems)
	}
}

func TestExport_aSharedPrototypePlaysFromDisk(t *testing.T) {
	h := start(t, bakery(t))
	out, err := h.service.Export(h.context(), delivering.ExportInput{Format: "prototype"})
	if err != nil || len(out.Files) != 2 || len(out.Notes) != 0 {
		t.Fatal(out, err)
	}
	played(t, h, "exports/order.html", `
		if (document.getElementById('canvas')) throw new Error('there is a way to a canvas');
		// Skipping ahead right away sends a step to a screen that has only just come into sight.
		await until(() => shows('Breads'));
		document.querySelectorAll('#steps button')[8].click();
		await until(() => document.body.dataset.mode === 'ended');
		if (!shows('Ready')) throw new Error('ends on ' + front()?.title);
		if (!front().srcdoc || front().getAttribute('sandbox') !== 'allow-scripts allow-forms') throw new Error('not sandboxed');
		document.getElementById('previous').click();
		await until(() => document.body.dataset.mode === 'paused' && shows('Ready'));
		document.querySelectorAll('#steps button')[5].click();
		await until(() => document.body.dataset.mode === 'paused' && shows('Pay'));
		document.getElementById('restart').click();
		await until(() => document.body.dataset.mode === 'playing' && shows('Breads'));
		window.dispatchEvent(new KeyboardEvent('keydown', {key: 'Escape'}));
		if (!location.pathname.endsWith('order.html')) throw new Error('Escape left the file');`)
	played(t, h, "exports/declined.html", `
		await until(() => document.body.dataset.mode === 'ended');
		if (!shows('Pay')) throw new Error('ends on ' + front()?.title);`)
}

func TestExport_aSharedFrameIsMovedThroughByHand(t *testing.T) {
	h := start(t, bakery(t))
	out, err := h.service.Export(h.context(), delivering.ExportInput{Format: "prototype", Targets: []string{"breads"}})
	if err != nil || len(out.Files) != 1 {
		t.Fatal(out, err)
	}
	played(t, h, "exports/breads.html", `
		const tap = (name) => front().contentWindow.postMessage({oac: 1, type: 'do', id: 1, step: {tap: name}}, '*');
		await until(() => shows('Breads') && document.body.classList.contains('free'));
		tap('order');
		await until(() => shows('Pay'));
		tap('back');
		await until(() => shows('Breads'));
		const width = document.getElementById('width');
		width.value = '820';
		width.dispatchEvent(new Event('change'));
		const device = document.getElementById('device');
		await until(() => device.style.width === '820px' && front().offsetWidth === 820);
		document.getElementById('edge').dispatchEvent(new KeyboardEvent('keydown', {key: 'ArrowRight', bubbles: true}));
		await until(() => front().offsetWidth === 830);`)
}

func TestExport_refusesAPrototypeOfWhatIsNotThere(t *testing.T) {
	h := start(t, shop)
	_, err := h.service.Export(h.context(), delivering.ExportInput{Format: "prototype", Targets: []string{"nope"}})
	wantFault(t, err, fault.NotFound, "flow.missing")
}
