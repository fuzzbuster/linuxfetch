package main

import (
	"image/png"
	"os"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestScrollIsolate(t *testing.T) {
	viewA := func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() {
			ui.Scroll(c).Grow(1).Children(func() {
				ui.Column(c).Padding(20).Gap(8).FillWidth().Children(func() {
					ui.Text(c, "SCROLL A TEXT").FontSize(20)
				})
			})
		})
	}
	save(t, "/tmp/scroll-a.png", viewA)

	viewB := func(c *ui.Context) {
		th := c.Theme()
		ui.Column(c).Fill().Children(func() {
			ui.Row(c).Grow(1).Children(func() {
				ui.Column(c).Width(250).Fill().Background(th.Surface).Children(func() {
					ui.Text(c, "SIDEBAR").Padding(10)
				})
				ui.Scroll(c).Grow(1).Children(func() {
					ui.Column(c).Padding(20).Gap(8).FillWidth().Children(func() {
						ui.Text(c, "SCROLL B TEXT").FontSize(20)
					})
				})
			})
		})
	}
	save(t, "/tmp/scroll-b.png", viewB)
}

func save(t *testing.T, path string, view func(*ui.Context)) {
	t.Helper()
	ter := ui.NewTester(view, 600, 400)
	ter.Frame()
	img := ter.Image()
	if img == nil {
		t.Fatalf("no image for %s", path)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	png.Encode(f, img)
	t.Logf("wrote %s", path)
}
