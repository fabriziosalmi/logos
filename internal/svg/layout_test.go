package svg

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

var transformRe = regexp.MustCompile(`<g transform="translate\((\S+), (\S+)\) scale\((\S+)\)"`)

func renderText(opts RenderOptions) string {
	opts.Scene, opts.Color1, opts.Animation, opts.Shape = "pure", "blue", "static", "atom"
	return string(Render(opts).SVG)
}

// Every format must show the logo: at least a quarter of the short side, and
// inside the canvas.
func TestEveryFormatShowsTheLogo(t *testing.T) {
	for name, dim := range Formats {
		out := renderText(RenderOptions{Format: name})
		x, y, scale := 0.0, 0.0, 1.0
		if m := transformRe.FindStringSubmatch(out); m != nil {
			for i, v := range []*float64{&x, &y, &scale} {
				f, err := strconv.ParseFloat(m[i+1], 64)
				if err != nil {
					t.Fatalf("%s: %v", name, err)
				}
				*v = f
			}
		}
		size := 32 * scale
		w, h := float64(dim.Width), float64(dim.Height)
		if size < min(w, h)/4 || x < 0 || y < 0 || x+size > w+0.1 || y+size > h+0.1 {
			t.Errorf("%s (%gx%g): the logo is %g wide at %g,%g", name, w, h, size, x, y)
		}
	}
}

func TestUnknownFormatRendersAsFavicon(t *testing.T) {
	if out := renderText(RenderOptions{Format: "banana"}); strings.Contains(out, "scale(0)") {
		t.Error("an unknown format hides the logo")
	}
}

// A title covers an icon, so it is drawn only where the layout has room.
func TestTitleIsDrawnOnlyWhereThereIsRoom(t *testing.T) {
	withText := map[string]bool{"avatar": true, "instagram-post": true}
	for name, dim := range Formats {
		out := renderText(RenderOptions{Format: name, A11yTitle: true, Text: TextParams{Title: "Acme", Subtitle: "Tools"}})
		want := withText[name] || dim.Width != dim.Height
		if got := strings.Contains(out, `class="typography"`); got != want {
			t.Errorf("%s: title drawn %v, want %v", name, got, want)
		}
		if !strings.Contains(out, `<title id="logo-title">Acme</title>`) {
			t.Errorf("%s: the accessible title is missing", name)
		}
	}
}

func TestLayoutOfOriginalFormats(t *testing.T) {
	for name, want := range map[string]string{
		"avatar":  "translate(128, 128) scale(8)",
		"og-card": "translate(472, 147) scale(8)",
		"hero":    "translate(720, 220) scale(15)",
	} {
		if out := renderText(RenderOptions{Format: name}); !strings.Contains(out, want) {
			t.Errorf("%s is not drawn at %s", name, want)
		}
	}
}

func TestBadgeFollowsTheCanvas(t *testing.T) {
	for name, dim := range Formats {
		out := renderText(RenderOptions{Format: name, Badge: 3})
		var cx, cy, r float64
		_, badge, _ := strings.Cut(out, `<g class="badge">`)
		if _, err := fmt.Sscanf(strings.TrimSpace(badge), `<circle cx="%g" cy="%g" r="%g"`, &cx, &cy, &r); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		side := float64(min(dim.Width, dim.Height))
		if cx < float64(dim.Width)/2 || cx+r > float64(dim.Width) || r < side/25 {
			t.Errorf("%s: badge at %g with radius %g on a width of %d", name, cx, r, dim.Width)
		}
	}
}

func TestCustomPathKeepsItsOwnCanvas(t *testing.T) {
	out := renderText(RenderOptions{Format: "avatar", CustomPath: "M0 0h256v256z"})
	if !strings.Contains(out, `viewBox="0 0 256 256"`) || strings.Contains(out, "<g transform=") {
		t.Error("a path drawn on the 256 grid is moved out of its canvas")
	}
}
