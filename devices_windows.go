package main

import "github.com/egoist/mygo"

type Device struct {
	ID      int    `json:"id"`
	Name    string `json:"name"`
	Current bool   `json:"current"`
}

// MyGo's WASAPI backend follows the Windows default endpoint.
func (d *Desktop) Devices() []Device {
	return []Device{
		{ID: 0, Name: "跟随系统默认设备", Current: true},
		{ID: 1, Name: "打开 Windows 声音设置…"},
	}
}

func (d *Desktop) Output(id int) error {
	if id == 1 {
		return mygo.Shell.OpenExternal("ms-settings:sound")
	}
	return nil
}
