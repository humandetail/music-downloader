package main

import (
	"log"

	"github.com/egoist/mygo"
)

func installTray(items []*mygo.MenuItem) {
	icon, _ := files.ReadFile("assets/icon.png")
	tray, err := mygo.NewTray(mygo.TrayOptions{Icon: icon, ToolTip: "声屿", Menu: mygo.NewMenu(items)})
	if err != nil {
		log.Println(err)
	} else {
		mygo.App.OnWillQuit(func(*mygo.QuitEvent) { tray.Destroy() })
	}
}

func (*Desktop) MenuBar(title, artist, text string, playing bool, paint string) {}
