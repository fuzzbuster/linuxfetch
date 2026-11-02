package main

import (
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// LinuxFetch 是一个仿照 CrystalFetch 思路编写的 Linux 发行版 ISO 下载
// 工具：GUI 采用 mygo（github.com/egoist/mygo）的原生 UI 架构——
// 纯 Go 绘制，无 WebView，无 cgo，单个二进制即可运行。
func main() {
	a := newApp()
	mygo.App.WhenReady(func() {
		a.win = mygo.NewWindow(mygo.WindowOptions{
			Title:     T("app.title"),
			Width:     1040,
			Height:    720,
			MinWidth:  920,
			MinHeight: 640,
			Content:   ui.View(a.view),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
