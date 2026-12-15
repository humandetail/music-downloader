package main

/*
#cgo LDFLAGS: -framework Cocoa -framework QuartzCore
#include <stdlib.h>
void syInstall(void);
void syAddItem(const char *, const char *);
void syUpdate(const char *, const char *, const char *, int, const char *);
void syDestroy(void);
*/
import "C"

import (
	"unsafe"

	"github.com/egoist/mygo"
)

// All callbacks and AppKit objects live on the main thread.
var menuCommands = map[string]*mygo.MenuItem{}

//export syCommand
func syCommand(raw *C.char) {
	id := C.GoString(raw)
	if id == "quit" {
		mygo.App.Quit()
		return
	}
	item := menuCommands[id]
	item.Click(item, nil)
}

func installTray(items []*mygo.MenuItem) {
	C.syInstall()
	for _, item := range items {
		id, label := item.ID, item.Label
		if item.Role == mygo.RoleQuit {
			id, label = "quit", "退出声屿"
		}
		if item.Click != nil {
			menuCommands[id] = item
		}
		key, name := C.CString(id), C.CString(label)
		C.syAddItem(key, name)
		C.free(unsafe.Pointer(key))
		C.free(unsafe.Pointer(name))
	}
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) { C.syDestroy() })
}

func (*Desktop) MenuBar(title, artist, text string, playing bool, paint string) {
	mygo.RunOnMain(func() {
		name, by, line := C.CString(title), C.CString(artist), C.CString(text)
		var active C.int
		if playing {
			active = 1
		}
		style := C.CString(paint)
		C.syUpdate(name, by, line, active, style)
		C.free(unsafe.Pointer(style))
		C.free(unsafe.Pointer(name))
		C.free(unsafe.Pointer(by))
		C.free(unsafe.Pointer(line))
	})
}
