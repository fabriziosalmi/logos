package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fabriziosalmi/logos/internal/config"
	"github.com/fabriziosalmi/logos/internal/svg"
)

const testConfig = `
defaults:
  format: avatar
apps:
  guard: {color: blue, shape: shield, animation: static}
  sky: {color: blue, shape: star, animation: static}
  rocket: {color: blue, shape: "lucide:rocket", animation: static}
  plain: {color: blue, animation: static}
  broken: {color: blue, shape: banana}
`

// inFolder moves the test to a new folder that holds only the given files.
func inFolder(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(dir)
	t.Setenv("CONFIG_PATH", "")
	return dir
}

func run(args ...string) (code int, stdout, stderr string) {
	var out, errOut bytes.Buffer
	code = runCLI(args, &out, &errOut)
	return code, out.String(), errOut.String()
}

// mustRender returns the SVG and fails if anything but an SVG was written.
func mustRender(t *testing.T, args ...string) string {
	t.Helper()
	code, out, errOut := run(append([]string{"render"}, args...)...)
	if code != 0 || errOut != "" || !strings.HasPrefix(out, "<svg") {
		t.Fatalf("render %v: exit %d, stderr %q, stdout %.40q", args, code, errOut, out)
	}
	return out
}

func mustFail(t *testing.T, wantCode int, wantText string, args ...string) {
	t.Helper()
	code, out, errOut := run(args...)
	if code != wantCode || out != "" || !strings.Contains(errOut, wantText) {
		t.Errorf("%v: exit %d, stdout %.40q, stderr %q; want exit %d and %q", args, code, out, errOut, wantCode, wantText)
	}
}

func TestRenderFromFlagsNeedsNoConfig(t *testing.T) {
	inFolder(t, nil)
	mustRender(t, "--color=neon", "--animation=vortex")
}

func TestRenderDrawsIconPackShapes(t *testing.T) {
	inFolder(t, nil)
	circle := mustRender(t, "--shape=circle")
	for _, shape := range []string{"lucide:rocket", "hero:bolt"} {
		if mustRender(t, "--shape="+shape) == circle {
			t.Errorf("%s renders the circle fallback", shape)
		}
	}
}

func TestRenderRejectsUnknownNames(t *testing.T) {
	inFolder(t, nil)
	for flag, value := range map[string]string{
		"shape": "banana", "color": "#ff0000", "color2": "nocolor", "format": "poster", "animation": "dance",
	} {
		mustFail(t, 1, "unknown "+flag, "render", "--"+flag+"="+value)
	}
	mustFail(t, 1, "unknown shape", "render", "--shape=lucide:no-such-icon")
}

func TestRenderAcceptsEveryListedName(t *testing.T) {
	for _, s := range svg.ShapeNames() {
		mustRender(t, "--shape="+s)
	}
	for _, a := range svg.AnimationNames() {
		mustRender(t, "--animation="+a)
	}
	for f := range svg.Formats {
		mustRender(t, "--format="+f)
	}
}

func TestRenderAppUsesItsShape(t *testing.T) {
	inFolder(t, map[string]string{"config.yaml": testConfig})
	seen := map[string]string{}
	for _, app := range []string{"guard", "sky", "rocket", "plain"} {
		out := mustRender(t, app)
		if other, ok := seen[out]; ok {
			t.Errorf("%s and %s render the same SVG", app, other)
		}
		seen[out] = app
	}
	mustFail(t, 1, `unknown shape "banana"`, "render", "broken")
}

func TestRenderAppFormat(t *testing.T) {
	inFolder(t, map[string]string{"config.yaml": testConfig})
	byDefault := mustRender(t, "guard")
	if byDefault != mustRender(t, "--format=avatar", "guard") {
		t.Error("the default format of the config is not applied")
	}
	if byDefault == mustRender(t, "--format=favicon", "guard") {
		t.Error("--format does not override the default format of the config")
	}
}

func TestRenderAppRejectsWhatItWouldIgnore(t *testing.T) {
	inFolder(t, map[string]string{"config.yaml": testConfig})
	mustFail(t, 2, "flags go before the app name", "render", "guard", "--format", "hero")
	mustFail(t, 2, "not --color", "render", "--color=red", "guard")
}

func TestRenderAppNotFound(t *testing.T) {
	inFolder(t, map[string]string{"config.yaml": testConfig})
	mustFail(t, 1, "available: broken, guard, plain, rocket, sky", "render", "nobody")
	inFolder(t, nil)
	mustFail(t, 1, "use --config <file>", "render", "guard")
}

func TestConfigThatWasAskedForMustExist(t *testing.T) {
	inFolder(t, map[string]string{"config.sample.yaml": testConfig})
	mustRender(t, "guard")
	mustFail(t, 1, "missing.yaml", "render", "--config=missing.yaml", "guard")
	t.Setenv("CONFIG_PATH", "missing.yaml")
	mustFail(t, 1, "missing.yaml", "render", "guard")
}

func TestConfigOrder(t *testing.T) {
	const one = "apps:\n  %: {color: blue}\n"
	dir := inFolder(t, map[string]string{
		"config.yaml":        strings.Replace(one, "%", "local", 1),
		"config.sample.yaml": strings.Replace(one, "%", "sample", 1),
		"env.yaml":           strings.Replace(one, "%", "env", 1),
		"flag.yaml":          strings.Replace(one, "%", "flag", 1),
	})
	mustRender(t, "local")
	t.Setenv("CONFIG_PATH", filepath.Join(dir, "env.yaml"))
	mustRender(t, "env")
	mustRender(t, "--config=flag.yaml", "flag")
}

func TestServerConfigWithoutAFile(t *testing.T) {
	inFolder(t, nil)
	t.Setenv("PORT", "4321")
	cfg, path, err := loadConfig("")
	if err != nil || path != "" {
		t.Fatalf("path %q, error %v", path, err)
	}
	if err := config.Validate(cfg); err != nil {
		t.Fatalf("the built-in defaults are not valid: %v", err)
	}
	if cfg.Server.Port != 4321 {
		t.Errorf("port %d, PORT is not applied", cfg.Server.Port)
	}
}

func TestBrokenConfigIsAnError(t *testing.T) {
	inFolder(t, map[string]string{"config.yaml": "apps: [", "config.sample.yaml": testConfig})
	if _, _, err := loadConfig(""); err == nil {
		t.Error("a config.yaml that does not parse is skipped")
	}
}

func TestCommands(t *testing.T) {
	for _, arg := range []string{"help", "--help", "-h"} {
		if code, out, _ := run(arg); code != 0 || !strings.Contains(out, "logos render") {
			t.Errorf("%s: exit %d, stdout %q", arg, code, out)
		}
	}
	if code, out, _ := run("version"); code != 0 || out != version+"\n" {
		t.Errorf("version: exit %d, stdout %q", code, out)
	}
	mustFail(t, 2, `unknown command "serv"`, "serv")
	if code, _, errOut := run("render", "-h"); code != 0 || !strings.Contains(errOut, "-shape") {
		t.Errorf("render -h: exit %d, stderr %q", code, errOut)
	}
	if code, _, _ := run("render", "--variant=outline"); code != 2 {
		t.Errorf("an unknown flag exits with %d", code)
	}
}
