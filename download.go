package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo"
)

type downloadSource struct {
	name    string
	prefix  string
	latency time.Duration
	err     error
}

var probeClient = &http.Client{Timeout: 8 * time.Second}
var downloadClient = &http.Client{Timeout: 5 * time.Minute}

func rankSources(ctx context.Context, asset releaseAsset) []downloadSource {
	direct := downloadSource{name: "直连 GitHub"}
	if asset.Digest == "" {
		return []downloadSource{direct}
	}
	sources := []downloadSource{
		direct,
		{name: "ghfast.top", prefix: "https://ghfast.top/"},
		{name: "gh-proxy.com", prefix: "https://gh-proxy.com/"},
		{name: "ghproxy.net", prefix: "https://ghproxy.net/"},
	}
	result := make(chan downloadSource, len(sources))
	for _, source := range sources {
		go func(source downloadSource) {
			start := time.Now()
			resp, err := request(ctx, probeClient, http.MethodHead, source.prefix+asset.URL)
			if err == nil {
				resp.Body.Close()
			}
			source.err = err
			source.latency = time.Since(start)
			result <- source
		}(source)
	}

	var available []downloadSource
	directAvailable := false
	for range sources {
		source := <-result
		if source.err != nil {
			logMessage(ctx, "info", fmt.Sprintf("下载源 %s 未通过测速", source.name))
			continue
		}
		directAvailable = directAvailable || source.prefix == ""
		available = append(available, source)
	}
	sort.SliceStable(available, func(i, j int) bool {
		return available[i].latency < available[j].latency
	})
	// A failed HEAD does not rule out a successful direct GET.
	if !directAvailable {
		available = append(available, direct)
	}
	return available
}

func installHelper(ctx context.Context, store, version string, asset releaseAsset) error {
	logMessage(ctx, "info", "正在测试下载源速度...")
	var lastErr error
	for _, source := range rankSources(ctx, asset) {
		if err := ctx.Err(); err != nil {
			return err
		}
		logMessage(ctx, "info", fmt.Sprintf("尝试从 %s 下载...", source.name))
		staged, err := downloadAsset(ctx, store, source.prefix+asset.URL, asset, func(n int64) {
			if window := mygo.CallerWindow(ctx); window != nil {
				_ = downloadProgress.Emit(window, DownloadProgress{Downloaded: n, Total: asset.Size})
			}
		})
		if err != nil {
			logMessage(ctx, "warning", fmt.Sprintf("%s 下载失败：%v", source.name, err))
			lastErr = err
			continue
		}
		defer os.Remove(staged)
		if err := ctx.Err(); err != nil {
			return err
		}
		destination := filepath.Join(store, asset.Name)
		_, statErr := os.Lstat(destination)
		if err := os.Rename(staged, destination); err != nil {
			return fmt.Errorf("替换 Helper 文件失败：%w", err)
		}
		if err := writeAtomic(filepath.Join(store, versionFile), []byte(version)); err != nil {
			if errors.Is(statErr, os.ErrNotExist) {
				err = errors.Join(err, os.Remove(destination))
			}
			return fmt.Errorf("写入版本记录失败：%w", err)
		}
		cleanOlderHelpers(ctx, store, asset.Name)
		logMessage(ctx, "success", fmt.Sprintf("下载完成：%s（%s）", asset.Name, source.name))
		return nil
	}
	return fmt.Errorf("所有下载源均失败：%w", lastErr)
}

func downloadAsset(ctx context.Context, dir, address string, asset releaseAsset, progress func(int64)) (string, error) {
	progress(0)
	resp, err := request(ctx, downloadClient, http.MethodGet, address)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	body := bufio.NewReader(resp.Body)
	header, err := body.Peek(2)
	if err != nil || string(header) != "MZ" {
		return "", errors.New("下载内容不是 Windows 可执行文件")
	}
	file, err := os.CreateTemp(dir, ".rocom-download-*")
	if err != nil {
		return "", err
	}
	keep := false
	defer func() {
		if !keep {
			file.Close()
			os.Remove(file.Name())
		}
	}()

	hash := sha256.New()
	writer := io.MultiWriter(file, hash)
	reader := io.LimitReader(body, asset.Size+1)
	var total int64
	for {
		n, err := io.CopyN(writer, reader, 1<<20)
		total += n
		if n > 0 {
			progress(total)
		}
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", err
		}
	}
	if total != asset.Size {
		return "", fmt.Errorf("文件大小不符：收到 %d 字节，预期 %d 字节", total, asset.Size)
	}
	if expected := strings.TrimPrefix(asset.Digest, "sha256:"); expected != "" &&
		!strings.EqualFold(hex.EncodeToString(hash.Sum(nil)), expected) {
		return "", errors.New("Helper 文件的 SHA-256 校验失败")
	}
	if err := file.Close(); err != nil {
		return "", err
	}
	keep = true
	return file.Name(), nil
}

func cleanOlderHelpers(ctx context.Context, store, installed string) {
	entries, err := os.ReadDir(store)
	if err != nil {
		logMessage(ctx, "warning", fmt.Sprintf("读取旧版本文件失败：%v", err))
		return
	}
	for _, entry := range entries {
		name := entry.Name()
		if !entry.Type().IsRegular() || strings.EqualFold(name, installed) || !helperFilename(name) {
			continue
		}
		if err := os.Remove(filepath.Join(store, name)); err != nil {
			logMessage(ctx, "warning", fmt.Sprintf("清理 %s 失败：%v", name, err))
		} else {
			logMessage(ctx, "info", fmt.Sprintf("已清理旧文件：%s", name))
		}
	}
}
