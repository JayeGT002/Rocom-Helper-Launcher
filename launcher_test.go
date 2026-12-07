package main

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestLegacySettingsAndInstall(t *testing.T) {
	config := t.TempDir()
	switch runtime.GOOS {
	case "windows":
		t.Setenv("APPDATA", config)
	case "darwin":
		t.Setenv("HOME", config)
		config = filepath.Join(config, "Library", "Application Support")
	default:
		t.Setenv("XDG_CONFIG_HOME", config)
	}
	legacyPath := filepath.Join(config, "com.rocom.helper-launcher", "settings.json")
	if settingsPath() != legacyPath {
		t.Fatalf("settings path = %q, want %q", settingsPath(), legacyPath)
	}
	if err := os.MkdirAll(filepath.Dir(legacyPath), 0700); err != nil {
		t.Fatal(err)
	}
	parent := t.TempDir()
	legacyJSON := fmt.Sprintf(`{"game_path":"game.exe","wegame_path":"WeGame.exe","store_path":%q,"ask_before_update":false}`, parent)
	if err := os.WriteFile(legacyPath, []byte(legacyJSON), 0600); err != nil {
		t.Fatal(err)
	}
	settings, err := loadSettings()
	if err != nil {
		t.Fatal(err)
	}
	if settings.GamePath != "game.exe" || settings.WeGamePath != "WeGame.exe" || settings.StorePath != parent || settings.AskBeforeUpdate {
		t.Fatalf("legacy settings were not read: %+v", settings)
	}
	settings.AskBeforeUpdate = true
	if _, err := saveSettings(settings); err != nil {
		t.Fatal(err)
	}
	saved, err := loadSettings()
	if err != nil || saved != settings {
		t.Fatalf("saved settings = %+v, %v; want %+v", saved, err, settings)
	}

	store := settings.storeDir()
	if err := os.MkdirAll(store, 0700); err != nil {
		t.Fatal(err)
	}
	legacyExe := filepath.Join(store, "roco_helper-v3.8.1.exe")
	for _, filename := range []string{legacyExe, filepath.Join(store, "roco-helper-v4.1.1.exe")} {
		if err := os.WriteFile(filename, []byte("MZ"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(store, versionFile), []byte("v3.8.1\r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if exe, matched := findHelper(store, storedVersion(store)); exe != legacyExe || !matched {
		t.Fatalf("selected %q (version matched: %v), want %q", exe, matched, legacyExe)
	}
}

func TestReleaseFeedUsesTagAndPublishedAsset(t *testing.T) {
	feed := `<feed xmlns="http://www.w3.org/2005/Atom"><entry>
		<title>Release title with spaces</title>
		<link href="https://github.com/` + helperRepo + `/releases/tag/v4.1.1"/>
		<content type="html">&lt;p&gt;Updated &amp;amp; tested&lt;/p&gt;</content>
	</entry></feed>`
	release, err := readReleaseFeed(strings.NewReader(feed))
	if err != nil || release.tag != "v4.1.1" || release.notes != "<p>Updated &amp; tested</p>" {
		t.Fatalf("release = %+v, %v", release, err)
	}
	asset := releaseAsset{
		Name: "roco-helper-v4.1.1.exe",
		URL:  "https://github.com/" + helperRepo + "/releases/download/v4.1.1/roco-helper-v4.1.1.exe",
		Size: 16,
	}
	found, err := chooseWindowsAsset(release.tag, []releaseAsset{{Name: "roco-helper-v4.1.1.apk"}, asset})
	if err != nil || found != asset {
		t.Fatalf("asset = %+v, %v; want %+v", found, err, asset)
	}
}

func TestDownloadRejectsBadContentAndKeepsInstalledHelper(t *testing.T) {
	store := t.TempDir()
	old := filepath.Join(store, "roco_helper-v3.8.1.exe")
	if err := os.WriteFile(old, []byte("MZ old"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(store, versionFile), []byte("v3.8.1"), 0600); err != nil {
		t.Fatal(err)
	}
	payload := []byte("MZ new helper")
	testRelease := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(payload)
	}))
	defer testRelease.Close()
	asset := releaseAsset{Size: int64(len(payload)), Digest: "sha256:" + strings.Repeat("a", 64)}
	if _, err := downloadAsset(context.Background(), store, testRelease.URL, asset, func(int64) {}); err == nil {
		t.Fatal("download accepted bytes with the wrong SHA-256")
	}
	entries, err := os.ReadDir(store)
	if err != nil || len(entries) != 2 {
		t.Fatalf("failed download left unexpected files: %v, %v", entries, err)
	}
	if exe, matched := findHelper(store, storedVersion(store)); exe != old || !matched {
		t.Fatalf("failed download displaced installed helper: %q, %v", exe, matched)
	}

	asset.Digest = fmt.Sprintf("sha256:%x", sha256.Sum256(payload))
	staged, err := downloadAsset(context.Background(), store, testRelease.URL, asset, func(int64) {})
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(staged)
	if err != nil || string(data) != string(payload) {
		t.Fatalf("staged data = %q, %v", data, err)
	}

	asset.Name = "roco-helper-v4.1.1.exe"
	asset.URL = testRelease.URL
	asset.Digest = ""
	if err := installHelper(context.Background(), store, "v4.1.1", asset); err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(store, asset.Name)
	if exe, matched := findHelper(store, storedVersion(store)); exe != want || !matched {
		t.Fatalf("installed helper = %q, %v; want %q", exe, matched, want)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatalf("old helper remains after a successful install: %v", err)
	}
}
