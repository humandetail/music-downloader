package main

import (
	"embed"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
)

//go:embed dist assets/icon.png
var files embed.FS

var transport = mygo.NewEvent[string]("transport")
var scrub = mygo.NewEvent[float64]("scrub")
var miniState = mygo.NewEvent[string]("miniState")
var line = mygo.NewEvent[string]("line")
var ended = mygo.NewEvent[int]("ended")

func (d *Desktop) Mini(enable bool) {
	mygo.RunOnMain(func() {
		show, hide := d.main, d.mini
		if enable {
			show, hide = hide, show
		}
		show.Show()
		show.Focus()
		hide.Hide()
	})
}
func (d *Desktop) Pin(pin bool)            { d.mini.SetAlwaysOnTop(pin) }
func (d *Desktop) Action(action string)    { transport.Emit(d.main, action) }
func (d *Desktop) UpdateMini(state string) { miniState.Emit(d.mini, state) }

func (d *Desktop) Caption(text string) { line.Emit(d.floating, text) }
func (d *Desktop) Floating(show bool) {
	if show {
		d.floating.Show()
	} else {
		d.floating.Hide()
	}
}
func (d *Desktop) ready() {
	page := mygo.PageOptions{BackgroundThrottling: mygo.ThrottlingOff}
	d.floating = mygo.NewWindow(mygo.WindowOptions{Title: "声屿 · 桌面歌词", URL: "/caption", Hidden: true, AlwaysOnTop: true, Width: 640, Height: 88, MinWidth: 340, MinHeight: 72, Page: page, Frameless: true, BackgroundColor: "#211d1c"})
	d.mini = mygo.NewWindow(mygo.WindowOptions{Title: "声屿 · 迷你播放器", URL: "/mini", Hidden: true, AlwaysOnTop: true, Width: 408, Height: 144, DisableResize: true, Page: page, BackgroundColor: "#211d1c"})
	d.main = mygo.NewWindow(mygo.WindowOptions{Title: "声屿", URL: "/", Width: 1220, Height: 800, MinWidth: 820, MinHeight: 580, Page: page, BackgroundColor: "#161414"})
	quitting := false
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) { quitting = true })
	mygo.App.OnQuitCanceled(func() { quitting = false })
	for _, w := range []*mygo.Window{d.main, d.mini, d.floating} {
		w.OnClose(func(e *mygo.CloseEvent) {
			if !quitting {
				e.PreventDefault()
				w.Hide()
			}
		})
	}
	mygo.App.OnActivate(func(visible bool) {
		if !visible {
			d.Mini(false)
		}
	})
	mygo.App.OnSecondInstance(func([]string, string) { d.Mini(false) })
	mygo.NowPlaying.OnCommand(func(cmd mygo.MediaCommand, position time.Duration) {
		switch cmd {
		case mygo.MediaPrevious:
			d.Action("prev")
		case mygo.MediaNext:
			d.Action("next")
		case mygo.MediaPlay:
			d.Action("play")
		case mygo.MediaPause:
			d.Action("pause")
		case mygo.MediaSeek:
			scrub.Emit(d.main, position.Seconds())
		}
	})
	items := []*mygo.MenuItem{
		{Label: "打开声屿", Click: func(*mygo.MenuItem, *mygo.Window) { d.Mini(false) }},
		{Label: "迷你播放器", Click: func(*mygo.MenuItem, *mygo.Window) { d.Mini(true) }}, mygo.Separator(),
	}
	for _, binding := range []struct{ action, key, label string }{
		{"prev", "Left", "上一首"}, {"toggle", "Space", "播放 / 暂停"}, {"next", "Right", "下一首"},
	} {
		shortcut := "Cmd+Ctrl+Alt+" + binding.key
		if err := mygo.GlobalShortcut.Register(shortcut, func() { d.Action(binding.action) }); err != nil {
			log.Println(shortcut, err)
			d.unavailable = append(d.unavailable, shortcut)
		}
		items = append(items, &mygo.MenuItem{Label: binding.label, Click: func(*mygo.MenuItem, *mygo.Window) { d.Action(binding.action) }})
	}
	items = append(items, mygo.Separator(), &mygo.MenuItem{Role: mygo.RoleQuit})
	icon, _ := files.ReadFile("assets/icon.png")
	tray, err := mygo.NewTray(mygo.TrayOptions{Icon: icon, ToolTip: "声屿", Menu: mygo.NewMenu(items)})
	if err != nil {
		log.Println(err)
	} else {
		mygo.App.OnWillQuit(func(*mygo.QuitEvent) { tray.Destroy() })
	}
}

func main() {
	d := &Desktop{}
	mygo.Bind(d)
	if len(os.Args) == 2 && os.Args[1] == "--bindings" {
		if err := mygo.WriteTypeScript("src/mygo.ts"); err != nil {
			log.Fatal(err)
		}
		return
	}
	mygo.App.SetName("声屿")
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	frontend, _ := fs.Sub(files, "dist")
	if err := mygo.Protocol.Handle("mygo", d.handler(mygo.FileServer(frontend))); err != nil {
		log.Fatal(err)
	}
	root, err := os.UserConfigDir()
	if err != nil {
		log.Fatal(err)
	}
	if err = d.openDB(filepath.Join(root, "app.shengyu.player")); err != nil {
		log.Fatal(err)
	}
	mygo.App.WhenReady(d.ready)
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) { d.close() })
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
