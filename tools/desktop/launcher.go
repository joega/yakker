//go:build gio && linux && !yakker_portable

package main

import (
	_ "embed"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const desktopID = "io.github.joega.Yakker"

//go:embed yakker.svg
var launcherIcon string

//go:embed yakker.desktop
var launcherTemplate string

func init() {
	flag.Func("omarchy-widget", "install or roll back the bundled Omarchy widget without editing the bar", func(mode string) error {
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		dir := filepath.Join(filepath.Dir(exe), "..", "share", "omarchy")
		script := filepath.Join(dir, "install.sh")
		if _, err = os.Stat(script); err != nil {
			return errors.New("use a Yakker AppImage that includes the Omarchy widget")
		}
		args := []string{script}
		switch mode {
		case "install":
			args = append(args, "--source", filepath.Join(dir, "plugins", "io.github.joega.yakker-gio"))
		case "rollback":
			args = append(args, "--rollback")
		default:
			return errors.New("use install or rollback")
		}
		cmd := exec.Command("/usr/bin/bash", args...)
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err = cmd.Run(); err != nil {
			return err
		}
		os.Exit(0)
		return nil
	})

	flag.Func("launcher", "install or remove the user menu entry", func(mode string) error {
		exe := os.Getenv("APPIMAGE")
		if exe == "" {
			var err error
			exe, err = os.Executable()
			if err != nil {
				return err
			}
		}
		data := os.Getenv("XDG_DATA_HOME")
		if !filepath.IsAbs(data) {
			home, err := os.UserHomeDir()
			if err != nil {
				return err
			}
			data = filepath.Join(home, ".local", "share")
		}
		if err := launcher(mode, exe, data); err != nil {
			return err
		}
		fmt.Println("Yakker launcher", mode, "complete")
		os.Exit(0)
		return nil
	})
}

func launcher(mode, exe, data string) error {
	if mode != "install" && mode != "remove" {
		return errors.New("use install or remove")
	}
	if !filepath.IsAbs(exe) || strings.ContainsAny(exe, "\n\r\t") {
		return errors.New("unsupported executable path")
	}
	// Desktop files unescape the value before parsing the quoted Exec argument.
	quoted := strings.NewReplacer(`\`, `\\\\`, `"`, `\\"`, "$", `\\$`, "\x60", "\\\\\x60", "%", "%%").Replace(exe)
	entry := strings.Replace(launcherTemplate, "Exec=yakker-gio", `Exec="`+quoted+`"`, 1)
	icon := filepath.Join(data, "icons/hicolor/scalable/apps", desktopID+".svg")
	menu := filepath.Join(data, "applications", desktopID+".desktop")
	for _, path := range []string{icon, menu} {
		old, err := os.ReadFile(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if path == menu && !strings.Contains(string(old), "\nX-Yakker-Gio=true\n") || path == icon && string(old) != launcherIcon {
			return fmt.Errorf("another launcher owns %s", path)
		}
	}
	if mode == "remove" {
		for _, path := range []string{menu, icon} {
			if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
		return nil
	}
	if err := writeLauncher(icon, launcherIcon); err != nil {
		return err
	}
	return writeLauncher(menu, entry)
}

func writeLauncher(path, content string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".yakker-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString(content)
	if err = errors.Join(err, f.Chmod(0644), f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
