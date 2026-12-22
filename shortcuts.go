package main

import (
	"encoding/json"
	"errors"
	"runtime"
	"strings"

	"github.com/egoist/mygo"
)

func (d *Desktop) Shortcuts() []string {
	raw, _ := d.read("shortcuts")
	var keys []string
	if json.Unmarshal([]byte(raw), &keys) == nil && len(keys) == 3 {
		return keys
	}
	prefix := "Ctrl+Alt+"
	if runtime.GOOS == "darwin" {
		prefix = "Cmd+" + prefix
	}
	return []string{prefix + "Left", prefix + "Space", prefix + "Right"}
}

func (d *Desktop) registerKeys(keys []string) {
	d.unavailable = nil
	for i, action := range []string{"prev", "toggle", "next"} {
		if keys[i] == "" {
			continue
		}
		if err := mygo.GlobalShortcut.Register(keys[i], func() { d.Action(action) }); err != nil {
			d.unavailable = append(d.unavailable, keys[i])
		}
	}
}

func (d *Desktop) SetShortcuts(keys []string) error {
	if len(keys) != 3 {
		return errors.New("需要三个快捷键")
	}
	for i, key := range keys {
		keys[i] = strings.TrimSpace(key)
		if keys[i] != "" && !strings.Contains(keys[i], "+") {
			return errors.New("请使用组合键，例如 Ctrl+Alt+Left")
		}
	}
	d.keysMu.Lock()
	defer d.keysMu.Unlock()
	old := d.Shortcuts()
	mygo.GlobalShortcut.UnregisterAll()
	d.registerKeys(keys)
	var err error
	if len(d.unavailable) > 0 {
		err = errors.New("快捷键无效或被占用：" + strings.Join(d.unavailable, "、"))
	} else {
		raw, _ := json.Marshal(keys)
		err = d.Remember("shortcuts", string(raw))
	}
	if err != nil {
		mygo.GlobalShortcut.UnregisterAll()
		d.registerKeys(old)
	}
	return err
}
