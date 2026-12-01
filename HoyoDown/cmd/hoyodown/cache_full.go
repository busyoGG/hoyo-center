package main

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"net/http"
	"strings"
)

// Cache all official categories, without generating runtime metadata, opening
// game directories, or claiming the resources form a runnable installation.
func getAllCacheAssets(ctx context.Context, client *http.Client, requestURL string) ([]asset, int64, int64, error) {
	var build buildBranch
	if err := getJSON(ctx, client, requestURL, &build); err != nil {
		return nil, 0, 0, err
	}
	if build.Retcode != 0 {
		return nil, 0, 0, fmt.Errorf("getBuild failed: %s (%d)", build.Message, build.Retcode)
	}
	if len(build.Data.Manifests) == 0 {
		return nil, 0, 0, fmt.Errorf("官方暂未提供完整资源清单")
	}
	var assets []asset
	var total int64
	categories := map[string]bool{}
	for _, m := range build.Data.Manifests {
		if m.MatchingField == "" || categories[m.MatchingField] {
			return nil, 0, 0, fmt.Errorf("官方资源分类缺失或重复")
		}
		categories[m.MatchingField] = true
		if m.Manifest.ID == "" || m.ManifestDownload.URLPrefix == "" || m.ChunkDownload.URLPrefix == "" {
			return nil, 0, 0, fmt.Errorf("官方资源分类 %s 清单不完整", m.MatchingField)
		}
		if bool(m.ManifestDownload.Encryption) || bool(m.ChunkDownload.Encryption) {
			return nil, 0, 0, fmt.Errorf("资源分类 %s 使用尚不支持的加密方式", m.MatchingField)
		}
		u := strings.TrimRight(m.ManifestDownload.URLPrefix, "/") + "/" + m.Manifest.ID + m.ManifestDownload.URLSuffix
		data, err := getBytes(ctx, client, u)
		if err != nil {
			return nil, 0, 0, err
		}
		if bool(m.ManifestDownload.Compression) {
			data, err = zstdDecompress(data, int64(m.Manifest.UncompressedSize))
			if err != nil {
				return nil, 0, 0, err
			}
		}
		if m.Manifest.Checksum != "" {
			sum := md5.Sum(data)
			if !strings.EqualFold(hex.EncodeToString(sum[:]), m.Manifest.Checksum) {
				return nil, 0, 0, fmt.Errorf("官方资源清单校验失败")
			}
		}
		if m.Manifest.UncompressedSize > 0 && int64(len(data)) != int64(m.Manifest.UncompressedSize) {
			return nil, 0, 0, fmt.Errorf("官方资源清单大小不匹配")
		}
		proto, err := parseManifestProto(data)
		if err != nil {
			return nil, 0, 0, err
		}
		chunks := chunksInfo{BaseURL: m.ChunkDownload.URLPrefix, UseCompression: bool(m.ChunkDownload.Compression)}
		for _, p := range proto {
			a, err := assetFromProto(p, chunks)
			if err != nil {
				return nil, 0, 0, err
			}
			if !a.IsDir {
				a.Name = m.MatchingField + "/" + a.Name
				total += a.Size
				assets = append(assets, a)
			}
		}
	}
	if !categories["game"] || len(assets) == 0 {
		return nil, 0, 0, fmt.Errorf("官方资源清单缺少游戏本体")
	}
	return assets, total, total, nil
}
