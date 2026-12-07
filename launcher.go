package main

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sync"

	"github.com/egoist/mygo"
	"github.com/gofrs/flock"

	"github.com/JayeGT002/Rocom-Helper-Launcher/internal/helperpanel"
)

type Launcher struct {
	files sync.Mutex
	panel helperpanel.Panel
}

// OpenHelperPanel opens the independent Helper panel window.
func (l *Launcher) OpenHelperPanel(ctx context.Context) error {
	return l.panel.Open(ctx)
}

type VersionInfo struct {
	Latest    string `json:"latest"`
	Local     string `json:"local"`
	Updated   string `json:"updated"`
	Notes     string `json:"notes"`
	GitHubOK  bool   `json:"github_ok"`
	Installed bool   `json:"installed"`
}

type LogMessage struct {
	Level string `json:"level"`
	Msg   string `json:"msg"`
}

type DownloadProgress struct {
	Downloaded int64 `json:"downloaded"`
	Total      int64 `json:"total"`
}

var backendLog = mygo.NewEvent[LogMessage]("backend-log")
var downloadProgress = mygo.NewEvent[DownloadProgress]("download-progress")

func logMessage(ctx context.Context, level, text string) {
	if window := mygo.CallerWindow(ctx); window != nil {
		_ = backendLog.Emit(window, LogMessage{Level: level, Msg: text})
	}
}

func (l *Launcher) CheckVersion(ctx context.Context) (VersionInfo, error) {
	info := VersionInfo{}
	settings, err := loadSettings()
	if err != nil {
		return info, err
	}
	store := settings.storeDir()
	version := storedVersion(store)
	path, matchesVersion := findHelper(store, version)
	info.Installed = path != ""
	if matchesVersion {
		info.Local = version
	}

	logMessage(ctx, "info", "正在检测 GitHub 版本...")
	release, err := latestRelease(ctx)
	if err != nil {
		logMessage(ctx, "error", fmt.Sprintf("获取最新版本失败：%v", err))
		return info, nil
	}
	info.Latest = release.tag
	info.Updated = release.updated
	info.Notes = release.notes
	info.GitHubOK = true
	return info, nil
}

func (l *Launcher) DownloadHelper(ctx context.Context) error {
	l.files.Lock()
	defer l.files.Unlock()

	settings, err := loadSettings()
	if err != nil {
		return err
	}
	store := settings.storeDir()
	if err := os.MkdirAll(store, 0700); err != nil {
		return fmt.Errorf("创建 Helper 目录失败：%w", err)
	}
	installLock := flock.New(filepath.Join(store, ".rocom-install.lock"))
	defer installLock.Close()
	locked, err := installLock.TryLock()
	if err != nil {
		return fmt.Errorf("锁定 Helper 目录失败：%w", err)
	}
	if !locked {
		return errors.New("另一个启动器窗口正在更新 Helper")
	}
	logMessage(ctx, "info", "正在获取 Helper 发布资产...")
	release, err := latestRelease(ctx)
	if err != nil {
		return err
	}
	asset, err := windowsAsset(ctx, release.tag)
	if err != nil {
		return err
	}
	logMessage(ctx, "info", fmt.Sprintf("目标版本：%s", release.tag))
	return installHelper(ctx, store, release.tag, asset)
}

func (l *Launcher) LaunchRocom() error {
	l.files.Lock()
	defer l.files.Unlock()

	settings, err := loadSettings()
	if err != nil {
		return err
	}
	store := settings.storeDir()
	path, _ := findHelper(store, storedVersion(store))
	if path == "" {
		return errors.New("未找到 Rocom Helper 可执行文件，请先下载")
	}
	if err := launchExecutable(path); err != nil {
		return fmt.Errorf("启动 Rocom Helper 失败：%w", err)
	}
	return nil
}

func (l *Launcher) LaunchGame(gameType string) error {
	settings, err := loadSettings()
	if err != nil {
		return err
	}
	var path string
	switch gameType {
	case "game":
		path = settings.GamePath
	case "wegame":
		path = settings.WeGamePath
	default:
		return fmt.Errorf("未知的启动类型：%s", gameType)
	}
	if path == "" {
		return fmt.Errorf("%s 路径未设置", gameType)
	}
	if err := launchExecutable(path); err != nil {
		return fmt.Errorf("启动 %s 失败：%w", gameType, err)
	}
	return nil
}

func launchExecutable(path string) error {
	absolutePath, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	cmd := exec.Command(absolutePath)
	cmd.Dir = filepath.Dir(absolutePath)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

func (l *Launcher) GetSettings() (Settings, error) {
	return loadSettings()
}

func (l *Launcher) SaveSettings(settings Settings) (Settings, error) {
	l.files.Lock()
	defer l.files.Unlock()
	return saveSettings(settings)
}

func (l *Launcher) BrowsePath(ctx context.Context, directory bool) (string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:    mygo.CallerWindow(ctx),
		Directory: directory,
	})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return paths[0], nil
}

func (l *Launcher) ConfirmRedownload(ctx context.Context) (bool, error) {
	settings, err := loadSettings()
	if err != nil {
		return false, err
	}
	store := settings.storeDir()
	version := storedVersion(store)
	path, matchesVersion := findHelper(store, version)
	if path == "" {
		return true, nil
	}
	message := "是否重新下载并替换现有 Helper？"
	if matchesVersion {
		message = fmt.Sprintf("是否重新下载并替换现有 Helper (%s)？", version)
	}
	result, err := mygo.Dialog.Message(mygo.MessageOptions{
		Parent:        mygo.CallerWindow(ctx),
		Type:          mygo.MessageWarning,
		Title:         "确认",
		Message:       message,
		Buttons:       []string{"重新下载", "取消"},
		DefaultButton: 1,
		CancelButton:  1,
	})
	return err == nil && result.Button == 0, err
}

func (l *Launcher) OpenReleaseLink(link string) error {
	target, err := url.Parse(link)
	if err != nil || target.Hostname() == "" || (target.Scheme != "https" && target.Scheme != "http") {
		return errors.New("更新日志链接无效")
	}
	return mygo.Shell.OpenExternal(target.String())
}
