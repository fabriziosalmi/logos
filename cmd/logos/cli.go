package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"slices"
	"strings"

	"github.com/fabriziosalmi/logos/internal/config"
	"github.com/fabriziosalmi/logos/internal/svg"
	"github.com/fabriziosalmi/logos/web"
)

const usage = `Usage:
  logos                            start the server
  logos render [flags]             write an SVG built from flags to stdout
  logos render [flags] <app-name>  write the SVG of an app registered in the config
  logos version                    print the version
  logos help                       print this help

Run "logos render -h" for the render flags.
`

// iconPacks are the embedded icon libraries, used as "pack:name" shapes.
var iconPacks = []string{"lucide", "hero"}

// runCLI runs a subcommand and returns the process exit code.
func runCLI(args []string, stdout, stderr io.Writer) int {
	switch args[0] {
	case "render":
		return render(args[1:], stdout, stderr)
	case "version", "--version", "-version":
		fmt.Fprintln(stdout, version)
		return 0
	case "help", "--help", "-help", "-h":
		fmt.Fprint(stdout, usage)
		return 0
	}
	fmt.Fprintf(stderr, "unknown command %q\n\n%s", args[0], usage)
	return 2
}

// loadConfig returns the configuration and the file it came from.
//
// A path that was asked for (the explicit argument, then CONFIG_PATH) must
// exist. Otherwise config.yaml and config.sample.yaml are tried in the current
// folder, then the built-in defaults apply and the returned path is empty.
func loadConfig(explicit string) (*config.Config, string, error) {
	if explicit == "" {
		explicit = os.Getenv("CONFIG_PATH")
	}
	if explicit != "" {
		cfg, err := config.Load(explicit)
		return cfg, explicit, err
	}
	for _, path := range []string{"config.yaml", "config.sample.yaml"} {
		cfg, err := config.Load(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		return cfg, path, err
	}
	return config.Default(), "", nil
}

// render handles: logos render [flags] and logos render [flags] <app-name>
func render(args []string, stdout, stderr io.Writer) int {
	// The icon pack loader logs; a render only writes an SVG or an error.
	slog.SetDefault(slog.New(slog.DiscardHandler))

	flags := flag.NewFlagSet("render", flag.ContinueOnError)
	flags.SetOutput(stderr)
	fFormat := flags.String("format", "favicon", "Output format: favicon, avatar, og-card, hero, ...")
	fScene := flags.String("scene", "pure", "Scene: pure, spotlight, grid, split")
	fColor := flags.String("color", "white", "Primary color (name, or hex without #)")
	fColor2 := flags.String("color2", "", "Gradient color (optional)")
	fAnimation := flags.String("animation", "static", "Animation name")
	fTheme := flags.String("theme", "dark", "Theme: dark, light, solid, glass, auto")
	fTexture := flags.String("texture", "", "Texture: none, grain, glass, noise, glitch, shadow, neon")
	fShape := flags.String("shape", "atom", "Shape: "+strings.Join(svg.ShapeNames(), ", ")+", or an icon such as lucide:rocket or hero:bolt")
	fTitle := flags.String("title", "", "Title text")
	fSubtitle := flags.String("subtitle", "", "Subtitle text")
	fStroke := flags.Float64("stroke", 0, "Stroke width override")
	fBadge := flags.Int("badge", 0, "Badge notification number")
	fConfig := flags.String("config", "", "Config file path (default: CONFIG_PATH, then config.yaml)")

	if err := flags.Parse(args); errors.Is(err, flag.ErrHelp) {
		return 0
	} else if err != nil {
		return 2
	}

	var opts svg.RenderOptions
	switch flags.NArg() {
	case 0:
		opts = svg.RenderOptions{
			Format:      *fFormat,
			Scene:       *fScene,
			Color1:      *fColor,
			Color2:      *fColor2,
			Animation:   *fAnimation,
			Theme:       *fTheme,
			Texture:     *fTexture,
			Shape:       *fShape,
			StrokeWidth: *fStroke,
			Badge:       *fBadge,
			Text:        svg.TextParams{Title: *fTitle, Subtitle: *fSubtitle},
		}
	case 1:
		// The look of an app comes from the config: a flag that would be
		// ignored is an error.
		format, ignored := "", []string{}
		flags.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "format":
				format = *fFormat
			case "config":
			default:
				ignored = append(ignored, "--"+f.Name)
			}
		})
		if len(ignored) > 0 {
			fmt.Fprintf(stderr, "with an app name only --format and --config apply, not %s\n", strings.Join(ignored, ", "))
			return 2
		}
		var err error
		if opts, err = appOptions(flags.Arg(0), format, *fConfig); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	default:
		fmt.Fprintf(stderr, "unexpected arguments after %q: %s (flags go before the app name)\n",
			flags.Arg(0), strings.Join(flags.Args()[1:], " "))
		return 2
	}

	if pack, _, ok := strings.Cut(opts.Shape, ":"); ok && slices.Contains(iconPacks, pack) {
		svg.LoadIconPack(pack, web.IconsFS, "icons/"+pack)
	}
	if err := checkNames(opts); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}

	opts.A11yTitle, opts.A11yDesc, opts.ReducedMotion = true, true, true
	if _, err := stdout.Write(svg.Render(opts).SVG); err != nil {
		fmt.Fprintf(stderr, "write SVG: %v\n", err)
		return 1
	}
	return 0
}

// appOptions builds the render options of an app registered in the config.
func appOptions(name, format, cfgPath string) (svg.RenderOptions, error) {
	cfg, path, err := loadConfig(cfgPath)
	if err != nil {
		return svg.RenderOptions{}, fmt.Errorf("config error: %w", err)
	}
	if path == "" {
		return svg.RenderOptions{}, fmt.Errorf("app %q not found: there is no config.yaml in this folder, use --config <file>", name)
	}
	app := cfg.Apps[name]
	if app == nil {
		names := make([]string, 0, len(cfg.Apps))
		for k := range cfg.Apps {
			names = append(names, k)
		}
		slices.Sort(names)
		return svg.RenderOptions{}, fmt.Errorf("app %q not found in %s. available: %s", name, path, strings.Join(names, ", "))
	}

	or := func(value, fallback string) string {
		if value == "" {
			return fallback
		}
		return value
	}
	return svg.RenderOptions{
		Format:    or(format, cfg.Defaults.Format),
		Scene:     or(app.Scene, cfg.Defaults.Scene),
		Color1:    app.Color,
		Color2:    app.Color2,
		Animation: or(app.Animation, cfg.Defaults.Animation),
		Theme:     or(app.Theme, cfg.Defaults.Theme),
		Texture:   or(app.Texture, cfg.Defaults.Texture),
		Shape:     or(app.Shape, cfg.Defaults.Shape),
		Text:      svg.TextParams{Title: app.Title, Subtitle: app.Subtitle},
		AppRole:   app.Subtitle,
	}, nil
}

// checkNames rejects the names that the renderer would silently replace with
// a fallback (white, the atom shape, the favicon size, no animation).
func checkNames(o svg.RenderOptions) error {
	if _, ok := svg.Formats[o.Format]; !ok {
		return fmt.Errorf("unknown format %q", o.Format)
	}
	if !svg.ValidColor(o.Color1) {
		return fmt.Errorf("unknown color %q: use a color name or a hex value without #", o.Color1)
	}
	if o.Color2 != "" && !svg.ValidColor(o.Color2) {
		return fmt.Errorf("unknown color2 %q: use a color name or a hex value without #", o.Color2)
	}
	if !svg.ValidAnimation(o.Animation) {
		return fmt.Errorf("unknown animation %q", o.Animation)
	}
	if _, isIcon := svg.GetIcon(o.Shape); !isIcon && !svg.ValidShape(o.Shape) {
		return fmt.Errorf("unknown shape %q", o.Shape)
	}
	return nil
}
