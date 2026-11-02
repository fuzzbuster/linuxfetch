package main

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

// distroBrand returns the official brand hue of a distribution, used for
// its logo chip in the sidebar and the header. The values are the distros'
// own brand colors, kept saturated enough that white text stays readable
// on top.
func distroBrand(id string) ui.Color {
	switch id {
	case "ubuntu":
		return ui.Hex("#E95420")
	case "debian":
		return ui.Hex("#D70A53")
	case "fedora":
		return ui.Hex("#3C6EB4")
	case "arch":
		return ui.Hex("#1793D1")
	case "opensuse":
		return ui.Hex("#73BA25")
	case "mint":
		return ui.Hex("#87BE4B")
	case "kali":
		return ui.Hex("#2E7CF6")
	case "rocky":
		return ui.Hex("#10B981")
	case "alma":
		return ui.Hex("#F11441")
	case "centos":
		return ui.Hex("#932279")
	}
	return ui.Hex("#2563eb")
}

// distroInitial returns the first ASCII letter of a distro name, upper
// cased, for the logo chip.
func distroInitial(name string) string {
	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
			return strings.ToUpper(string(r))
		}
	}
	if name == "" {
		return "?"
	}
	return name[:1]
}

// distroChip draws a distro's logo chip: a brand-colored rounded square
// with its initial, giving the sidebar and the header a recognizable
// identity without bundling logo assets.
func distroChip(c *ui.Context, d *Distro, size float32) {
	ui.Column(c).Width(size).Height(size).Radius(size / 3).Background(distroBrand(d.ID)).
		AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		ui.Text(c, distroInitial(d.Name)).FontSize(size * 0.52).Bold().TextColor(ui.Hex("#ffffff"))
	})
}

// appMark is the app's logo mark: an accent rounded square with the first
// letter, shown in the window headers.
func appMark(c *ui.Context, t *ui.Theme) {
	ui.Column(c).Width(26).Height(26).Radius(7).Background(t.Accent).
		AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		ui.Text(c, "L").FontSize(15).Bold().TextColor(t.AccentText)
	})
}

// card applies the shared surface-card look. It is used sparingly — the
// download panel is the one emphasized card on the main pane; everything
// else stays flat, divided by whitespace and hairlines.
func card(e ui.Element, t *ui.Theme) ui.Element {
	return e.Border(1, t.Border).Radius(8).Padding(12).Background(t.Surface)
}

// sectionTitle is the muted bold heading of a section (image list, file
// details, settings blocks).
func sectionTitle(c *ui.Context, t *ui.Theme, text string) {
	ui.Text(c, text).FontSize(12).Bold().TextColor(t.TextMuted)
}

// pill draws a small rounded label (reference-version notice, "selected"
// mark) tinted with the given color at low alpha so it reads on both
// themes.
func pill(c *ui.Context, color ui.Color, text string) {
	ui.Column(c).PaddingX(9).PaddingY(4).Radius(999).Background(color.Alpha(0.15)).Children(func() {
		ui.Text(c, text).FontSize(11).TextColor(color)
	})
}
