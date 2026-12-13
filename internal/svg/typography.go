package svg

import (
	"fmt"
	"html"
)

// TextParams holds typography configuration.
type TextParams struct {
	Title    string
	Subtitle string
}

// RenderTypography returns SVG text elements for title/subtitle.
func RenderTypography(text TextParams, format, scene, primaryHex string) string {
	dim := Formats[format]
	if text.Title == "" || fillsCanvas(format, dim) {
		return ""
	}

	title := html.EscapeString(text.Title)
	subtitle := html.EscapeString(text.Subtitle)

	titleSize, subSize := 48.0, 24.0
	titleYOffset, subGap := -10.0, 20.0
	if subtitle == "" {
		titleYOffset = 10
	}
	x := "50%"
	y := "75%"
	textAnchor := "middle"

	if format == "og-card" && scene == "split" {
		titleSize = 82
		subSize = 36
		x = "80px"
		y = "50%"
		textAnchor = "start"
	} else if format == "hero" {
		titleSize = 120
		subSize = 48
		y = "80%"
	} else if format != "og-card" && format != "avatar" {
		s := cardScale(dim)
		titleSize, subSize, titleYOffset, subGap = titleSize*s, subSize*s, titleYOffset*s, subGap*s
	}
	subYOffset := titleSize/2 + subGap

	result := fmt.Sprintf(`
    <g class="typography">
      <text x="%s" y="%s" dy="%spx" text-anchor="%s" fill="#ffffff" font-family="-apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, Helvetica, Arial, sans-serif" font-size="%spx" font-weight="800" letter-spacing="-0.03em">%s</text>`,
		x, y, num(titleYOffset), textAnchor, num(titleSize), title)

	if subtitle != "" {
		result += fmt.Sprintf(`
      <text x="%s" y="%s" dy="%spx" text-anchor="%s" fill="#%s" font-family="-apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, Helvetica, Arial, sans-serif" font-size="%spx" font-weight="500" opacity="0.8">%s</text>`,
			x, y, num(subYOffset), textAnchor, primaryHex, num(subSize), subtitle)
	}

	result += "\n    </g>"
	return result
}
