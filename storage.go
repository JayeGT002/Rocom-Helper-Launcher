package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const configID = "com.rocom.helper-launcher"
const versionFile = "version.txt"

type Settings struct {
	GamePath        string `json:"game_path"`
	WeGamePath      string `json:"wegame_path"`
	StorePath       string `json:"store_path"`
	AskBeforeUpdate bool   `json:"ask_before_update"`
}

func homeDir() string {
	path, err := os.UserHomeDir()
	if err != nil {
		return "."
	}
	return path
}

func settingsPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return filepath.Join(homeDir(), ".rocom-helper-launcher", "settings.json")
	}
	return filepath.Join(dir, configID, "settings.json")
}

func (s Settings) storeDir() string {
	return filepath.Join(s.StorePath, "RocomHelper")
}

func loadSettings() (Settings, error) {
	settings := Settings{StorePath: homeDir(), AskBeforeUpdate: true}
	data, err := os.ReadFile(settingsPath())
	if errors.Is(err, os.ErrNotExist) {
		return settings, nil
	}
	if err != nil {
		return settings, fmt.Errorf("读取设置失败：%w", err)
	}
	if err := json.Unmarshal(data, &settings); err != nil {
		return settings, fmt.Errorf("读取设置失败：%w", err)
	}
	if settings.StorePath == "" {
		settings.StorePath = homeDir()
	}
	return settings, nil
}

func saveSettings(settings Settings) (Settings, error) {
	if strings.TrimSpace(settings.StorePath) == "" {
		settings.StorePath = homeDir()
	}
	data, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return settings, err
	}
	path := settingsPath()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return settings, fmt.Errorf("创建设置目录失败：%w", err)
	}
	if err := writeAtomic(path, data); err != nil {
		return settings, fmt.Errorf("写入设置失败：%w", err)
	}
	return settings, nil
}

func writeAtomic(path string, data []byte) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".rocom-write-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, writeErr := file.Write(data)
	closeErr := file.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}

func storedVersion(store string) string {
	data, err := os.ReadFile(filepath.Join(store, versionFile))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

func helperFilename(name string) bool {
	name = strings.ToLower(name)
	return strings.HasSuffix(name, ".exe") &&
		(strings.HasPrefix(name, "roco-helper-") || strings.HasPrefix(name, "roco_helper-"))
}

func findHelper(store, version string) (string, bool) {
	entries, _ := os.ReadDir(store)
	version = strings.ToLower(version)
	var newest os.FileInfo
	for _, entry := range entries {
		if !helperFilename(entry.Name()) {
			continue
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		name := strings.ToLower(entry.Name())
		if version != "" && (name == "roco-helper-"+version+".exe" || name == "roco_helper-"+version+".exe") {
			return filepath.Join(store, entry.Name()), true
		}
		if newest == nil || info.ModTime().After(newest.ModTime()) {
			newest = info
		}
	}
	if newest != nil {
		return filepath.Join(store, newest.Name()), false
	}
	return "", false
}
