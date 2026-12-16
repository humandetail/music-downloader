package main

import (
	"archive/zip"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

func updateTarget(exe string) (string, error) { return exe, nil }

func stageUpdate(archive, dir string) error {
	z, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer z.Close()
	if len(z.File) != 1 || z.File[0].Name != "Shengyu.exe" || z.File[0].UncompressedSize64 > maxPackage {
		return errors.New("无效的 Windows 更新包")
	}
	src, err := z.File[0].Open()
	if err != nil {
		return err
	}
	defer src.Close()
	f, err := os.Create(filepath.Join(dir, "next.exe"))
	if err != nil {
		return err
	}
	_, err = io.Copy(f, src)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	return closeErr
}

const replaceWindows = `
$ErrorActionPreference='Stop'
$dir=$env:SHENGYU_STAGE
$target=$env:SHENGYU_TARGET
$backup=[IO.Path]::Combine($dir,'previous.exe')
$parent=Get-Process -Id $env:SHENGYU_PID -ErrorAction SilentlyContinue
if ($parent) { $parent.WaitForExit() }
try {
 [IO.File]::Replace([IO.Path]::Combine($dir,'next.exe'),$target,$backup)
 [Diagnostics.Process]::Start($target)
} catch {
 if ([IO.File]::Exists($backup)) {
  if ([IO.File]::Exists($target)) { [IO.File]::Delete($target) }
  [IO.File]::Move($backup,$target)
 }
 [Diagnostics.Process]::Start($target)
}
[IO.Directory]::Delete($dir,$true)
`

func startReplacement(dir, target, pid string) error {
	shell := filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	cmd := exec.Command(shell, "-NoProfile", "-NonInteractive", "-Command", replaceWindows)
	cmd.Env = append(os.Environ(), "SHENGYU_STAGE="+dir, "SHENGYU_TARGET="+target, "SHENGYU_PID="+pid)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Start()
}
