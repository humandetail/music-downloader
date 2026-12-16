package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func updateTarget(exe string) (string, error) {
	target, ok := strings.CutSuffix(exe, "/Contents/MacOS/shengyu")
	if !ok || !strings.HasSuffix(target, ".app") {
		return "", errors.New("请从已安装的声屿应用中更新")
	}
	return target, nil
}

func stageUpdate(archive, dir string) error {
	if err := exec.Command("/usr/bin/ditto", "-x", "-k", archive, dir).Run(); err != nil {
		return errors.New("解压更新失败")
	}
	bundle := filepath.Join(dir, "声屿.app")
	info, err := os.Stat(filepath.Join(bundle, "Contents/MacOS/shengyu"))
	if err != nil || !info.Mode().IsRegular() || info.Mode()&0111 == 0 {
		return errors.New("更新包缺少声屿程序")
	}
	return exec.Command("/usr/bin/codesign", "--verify", "--deep", "--strict", bundle).Run()
}

const replaceMac = `
while kill -0 "$3" 2>/dev/null; do /bin/sleep 0.2; done
if /bin/mv "$2" "$1/previous.app"; then
 if ! /bin/mv "$1/声屿.app" "$2" || ! /usr/bin/open "$2"; then
  if [ -e "$2" ]; then /bin/mv "$2" "$1/failed.app" || exit 1; fi
  /bin/mv "$1/previous.app" "$2" || exit 1
  /usr/bin/open "$2"
 fi
else
 /usr/bin/open "$2"
fi
/bin/rm -rf "$1"
`

func startReplacement(dir, target, pid string) error {
	return exec.Command("/bin/sh", "-c", replaceMac, "update", dir, target, pid).Start()
}
