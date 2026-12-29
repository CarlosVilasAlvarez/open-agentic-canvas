package config_test

import (
	"errors"
	"strconv"
	"testing"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/fault"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/infrastructure/config"
)

func env(values map[string]string) func(string) string {
	return func(name string) string { return values[name] }
}

func code(err error) string {
	var f *fault.Error
	if errors.As(err, &f) {
		return f.Code
	}
	return ""
}

func TestFromEnv_readsAndValidates(t *testing.T) {
	c, err := config.FromEnv(env(map[string]string{"OAC_PROJECT": "/p", "OAC_CHROMIUM": "/c", "OAC_PORT": "80"}))
	if err != nil || c != (config.Config{Project: "/p", Chromium: "/c", Port: 80}) {
		t.Errorf("%v %+v", err, c)
	}
	if c, err := config.FromEnv(env(nil)); err != nil || c != (config.Config{}) {
		t.Errorf("%v %+v", err, c)
	}
	for _, port := range []string{"x", "0", "70000", "5060", "6000"} {
		if _, err := config.FromEnv(env(map[string]string{"OAC_PORT": port})); code(err) != "config.invalid" {
			t.Errorf("%s: %v", port, err)
		}
	}
}

func TestRoot_findsTheNearestProject(t *testing.T) {
	isDir := func(path string) bool { return path == "/a/design" }
	tests := []struct{ named, dir, want, code string }{
		{"", "/a/b/c", "/a", ""},
		{"", "/a", "/a", ""},
		{"", "/x/y", "", "project.missing"},
		{"/a", "/x", "/a", ""},
		{"..", "/a/b", "/a", ""},
		{"/x", "/a", "", "project.missing"},
	}
	for _, test := range tests {
		got, err := config.Root(test.named, test.dir, isDir)
		if got != test.want || code(err) != test.code {
			t.Errorf("%+v: %q %v", test, got, err)
		}
	}
}

func TestIDAndPreferredPort_dependOnlyOnThePath(t *testing.T) {
	first := config.ID("/a")
	if again := config.ID("/a"); again != first || first == config.ID("/b") {
		t.Error("ids")
	}
	port := config.PreferredPort("/a")
	if port != config.PreferredPort("/a") || port < config.FirstPort || port >= config.FirstPort+config.Ports {
		t.Errorf("port %d", port)
	}
}

func TestPreferredPort_isOneThatBrowsersOpen(t *testing.T) {
	for i := range 20 * config.Ports {
		root := "/" + strconv.Itoa(i)
		if port := config.PreferredPort(root); port == 5060 || port == 5061 {
			t.Fatalf("%s: %d", root, port)
		}
	}
}
