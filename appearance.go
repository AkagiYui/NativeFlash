package main

import (
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func loadAppearance(path string) mygo.ThemeSource {
	if data, err := os.ReadFile(path); err == nil && strings.TrimSpace(string(data)) == string(mygo.ThemeDark) {
		return mygo.ThemeDark
	}
	return mygo.ThemeLight
}

func saveAppearance(path string, theme mygo.ThemeSource) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(string(theme)+"\n"), 0600)
}

func appearancePath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		log.Printf("无法获取偏好设置目录，外观仅本次生效: %v", err)
		return ""
	}
	return filepath.Join(dir, "NativeFlash", "appearance")
}

func (a *app) initAppearance(path string, apply func(mygo.ThemeSource)) {
	apply(loadAppearance(path))
	a.changeTheme = func(theme mygo.ThemeSource) {
		apply(theme)
		if path == "" {
			return
		}
		if err := saveAppearance(path, theme); err != nil {
			log.Printf("无法保存外观偏好: %v", err)
		}
	}
}

func (a *app) appearanceButton() {
	ui.Dynamic(func() {
		label, icon, target := "切换到暗色", moon, mygo.ThemeDark
		if ui.Current().Theme().Dark {
			label, icon, target = "切换到亮色", sun, mygo.ThemeLight
		}
		ui.Button("").Label(label).Tooltip(label).Style(quiet, s.Width(38), s.Height(34)).
			OnClick(func() { a.changeTheme(target) }).
			Children(func() { ui.Image(icon) })
	})
}

func colors(light, dark string) s.Color {
	return s.LightDark(s.Hex(light), s.Hex(dark))
}
