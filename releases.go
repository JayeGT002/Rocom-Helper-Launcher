package main

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"
)

const helperRepo = "h3110w0r1d-y/rocom-helper"
const releaseFeed = "https://github.com/" + helperRepo + "/releases.atom"
const releaseAPI = "https://api.github.com/repos/" + helperRepo + "/releases/tags/"

var metadataClient = &http.Client{Timeout: 15 * time.Second}

type releaseInfo struct {
	tag     string
	updated string
	notes   string
}

type releaseAsset struct {
	Name   string `json:"name"`
	URL    string `json:"browser_download_url"`
	Size   int64  `json:"size"`
	Digest string `json:"digest"`
}

func request(ctx context.Context, client *http.Client, method, address string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, address, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "RocomHelper-Launcher/1.0")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		resp.Body.Close()
		return nil, fmt.Errorf("HTTP %s", resp.Status)
	}
	return resp, nil
}

func latestRelease(ctx context.Context) (releaseInfo, error) {
	resp, err := request(ctx, metadataClient, http.MethodGet, releaseFeed)
	if err != nil {
		return releaseInfo{}, err
	}
	defer resp.Body.Close()
	return readReleaseFeed(resp.Body)
}

func readReleaseFeed(reader io.Reader) (releaseInfo, error) {
	var feed struct {
		Entries []struct {
			Updated string `xml:"updated"`
			Content string `xml:"content"`
			Links   []struct {
				Href string `xml:"href,attr"`
			} `xml:"link"`
		} `xml:"entry"`
	}
	if err := xml.NewDecoder(io.LimitReader(reader, 4<<20)).Decode(&feed); err != nil {
		return releaseInfo{}, fmt.Errorf("解析 GitHub Atom Feed 失败：%w", err)
	}
	if len(feed.Entries) == 0 {
		return releaseInfo{}, errors.New("GitHub Atom Feed 没有发布记录")
	}
	entry := feed.Entries[0]
	for _, link := range entry.Links {
		target, err := url.Parse(link.Href)
		if err != nil || target.Scheme != "https" || target.Host != "github.com" {
			continue
		}
		tag, ok := strings.CutPrefix(target.Path, "/"+helperRepo+"/releases/tag/")
		if ok && tag != "" {
			return releaseInfo{tag: tag, updated: entry.Updated, notes: entry.Content}, nil
		}
	}
	return releaseInfo{}, errors.New("GitHub Atom Feed 缺少版本标签")
}

func windowsAsset(ctx context.Context, tag string) (releaseAsset, error) {
	resp, err := request(ctx, metadataClient, http.MethodGet, releaseAPI+url.PathEscape(tag))
	if err != nil {
		return releaseAsset{}, fmt.Errorf("获取 GitHub 发布资产失败：%w", err)
	}
	defer resp.Body.Close()

	var release struct {
		Tag    string         `json:"tag_name"`
		Assets []releaseAsset `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&release); err != nil {
		return releaseAsset{}, fmt.Errorf("解析 GitHub 发布资产失败：%w", err)
	}
	if release.Tag != tag {
		return releaseAsset{}, errors.New("GitHub 返回的发布标签与请求不符")
	}
	return chooseWindowsAsset(tag, release.Assets)
}

func chooseWindowsAsset(tag string, assets []releaseAsset) (releaseAsset, error) {
	for _, name := range []string{"roco-helper-" + tag + ".exe", "roco_helper-" + tag + ".exe"} {
		for _, asset := range assets {
			if !strings.EqualFold(asset.Name, name) || !helperFilename(asset.Name) || strings.ContainsAny(asset.Name, "/\\:") {
				continue
			}
			target, err := url.Parse(asset.URL)
			if err != nil || target.Scheme != "https" || target.Host != "github.com" ||
				!strings.HasPrefix(target.Path, "/"+helperRepo+"/releases/download/") ||
				path.Base(target.Path) != asset.Name || asset.Size <= 0 {
				return releaseAsset{}, errors.New("Helper 发布资产信息无效")
			}
			if asset.Digest != "" {
				digest, ok := strings.CutPrefix(asset.Digest, "sha256:")
				decoded, err := hex.DecodeString(digest)
				if !ok || err != nil || len(decoded) != 32 {
					return releaseAsset{}, errors.New("Helper 发布资产的 SHA-256 无效")
				}
			}
			return asset, nil
		}
	}
	return releaseAsset{}, fmt.Errorf("版本 %s 没有可用的 Windows Helper 安装文件", tag)
}
