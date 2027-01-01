// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package config

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"
)

type ServerConfig struct {
	Listen      string   `toml:"listen" json:"listen"`
	BaseURL     string   `toml:"base_url" json:"base_url"`
	TrustProxy  bool     `toml:"trust_proxy" json:"trust_proxy"`
	CORSOrigins []string `toml:"cors_origins" json:"cors_origins"`
}

type AuthConfig struct {
	Username     string `toml:"username" json:"username"`
	PasswordHash string `toml:"password_hash" json:"password_hash,omitempty"`
}

type Source struct {
	ID      string   `toml:"id" json:"id"`
	Name    string   `toml:"name" json:"name"`
	Path    string   `toml:"path" json:"path"`
	Enabled bool     `toml:"enabled" json:"enabled"`
	Exclude []string `toml:"exclude" json:"exclude"`
}

type Target struct {
	ID             string `toml:"id" json:"id"`
	Name           string `toml:"name" json:"name"`
	Path           string `toml:"path" json:"path"`
	Mode           string `toml:"mode" json:"mode"`
	OnConflict     string `toml:"on_conflict" json:"on_conflict"`
	Template       string `toml:"template" json:"template"`
	SubdirTemplate string `toml:"subdir_template" json:"subdir_template"`
}

type OrganizeConfig struct {
	DefaultTarget       string `toml:"default_target" json:"default_target"`
	RequireWatched      bool   `toml:"require_watched" json:"require_watched"`
	MinStars            int    `toml:"min_stars" json:"min_stars"`
	KeepOrganizedInList bool   `toml:"keep_organized_in_list" json:"keep_organized_in_list"`
	ConfirmOrganize     bool   `toml:"confirm_organize" json:"confirm_organize"`
}

type PlaybackConfig struct {
	WatchedThreshold       float64 `toml:"watched_threshold" json:"watched_threshold"`
	SaveProgress           bool    `toml:"save_progress" json:"save_progress"`
	ResetProgressOnUnwatch bool    `toml:"reset_progress_on_unwatch" json:"reset_progress_on_unwatch"`
}

type ScanConfig struct {
	OnStart        bool     `toml:"on_start" json:"on_start"`
	Interval       string   `toml:"interval" json:"interval"`
	FollowSymlinks bool     `toml:"follow_symlinks" json:"follow_symlinks"`
	ExtraExt       []string `toml:"extra_ext" json:"extra_ext"`
}

type UIConfig struct {
	ConfirmDelete bool   `toml:"confirm_delete" json:"confirm_delete"`
	Theme         string `toml:"theme" json:"theme"`
}

type TranscodeConfig struct {
	Enabled        bool   `toml:"enabled" json:"enabled"`
	FFmpeg         string `toml:"ffmpeg" json:"ffmpeg"`
	CacheMaxMB     int    `toml:"cache_max_mb" json:"cache_max_mb"`
	Concurrency    int    `toml:"concurrency" json:"concurrency"`
	HWAccel        string `toml:"hwaccel" json:"hwaccel"`
	VAAPIDevice    string `toml:"vaapi_device" json:"vaapi_device"`
	SegmentSeconds int    `toml:"segment_seconds" json:"segment_seconds"`
}

type Config struct {
	Server    ServerConfig    `toml:"server" json:"server"`
	Auth      AuthConfig      `toml:"auth" json:"auth"`
	Sources   []Source        `toml:"sources" json:"sources"`
	Targets   []Target        `toml:"targets" json:"targets"`
	Organize  OrganizeConfig  `toml:"organize" json:"organize"`
	Playback  PlaybackConfig  `toml:"playback" json:"playback"`
	Scan      ScanConfig      `toml:"scan" json:"scan"`
	UI        UIConfig        `toml:"ui" json:"ui"`
	Transcode TranscodeConfig `toml:"transcode" json:"transcode"`
}

const DefaultTemplate = `{{ .Stars }}星-{{ .Tag }}-{{ .Name }}`

func Default() *Config {
	return &Config{
		Server: ServerConfig{Listen: "0.0.0.0:8099", BaseURL: "", TrustProxy: false, CORSOrigins: []string{}},
		Auth:   AuthConfig{Username: "admin"},
		Organize: OrganizeConfig{
			MinStars: 1, RequireWatched: true, KeepOrganizedInList: true, ConfirmOrganize: true,
		},
		Playback:  PlaybackConfig{WatchedThreshold: 0.9, SaveProgress: true, ResetProgressOnUnwatch: true},
		Scan:      ScanConfig{OnStart: true, Interval: "0"},
		UI:        UIConfig{ConfirmDelete: true, Theme: "auto"},
		Transcode: TranscodeConfig{
			FFmpeg: "ffmpeg", CacheMaxMB: 4096, Concurrency: 1,
			HWAccel: "auto", VAAPIDevice: "/dev/dri/renderD128", SegmentSeconds: 4,
		},
	}
}

func (c *Config) Normalize() {
	if c.Server.Listen == "" {
		c.Server.Listen = "0.0.0.0:8099"
	}
	c.Server.BaseURL = strings.TrimSpace(c.Server.BaseURL)
	if c.Server.BaseURL != "" {
		if !strings.HasPrefix(c.Server.BaseURL, "/") {
			c.Server.BaseURL = "/" + c.Server.BaseURL
		}
		c.Server.BaseURL = strings.TrimRight(c.Server.BaseURL, "/")
	}
	cleanedOrigins := make([]string, 0, len(c.Server.CORSOrigins))
	for _, o := range c.Server.CORSOrigins {
		o = strings.TrimRight(strings.TrimSpace(o), "/")
		if o != "" {
			cleanedOrigins = append(cleanedOrigins, o)
		}
	}
	c.Server.CORSOrigins = cleanedOrigins
	if c.Auth.Username == "" {
		c.Auth.Username = "admin"
	}
	for i := range c.Sources {
		if c.Sources[i].Name == "" {
			c.Sources[i].Name = c.Sources[i].ID
		}
	}
	for i := range c.Targets {
		t := &c.Targets[i]
		if t.Name == "" {
			t.Name = t.ID
		}
		if t.Mode == "" {
			t.Mode = "move"
		}
		if t.OnConflict == "" {
			t.OnConflict = "rename"
		}
		if t.Template == "" {
			t.Template = DefaultTemplate
		}
	}
	if len(c.Targets) > 0 {
		found := false
		for _, t := range c.Targets {
			if t.ID == c.Organize.DefaultTarget {
				found = true
			}
		}
		if !found {
			c.Organize.DefaultTarget = c.Targets[0].ID
		}
	} else {
		c.Organize.DefaultTarget = ""
	}
	if c.Transcode.FFmpeg == "" {
		c.Transcode.FFmpeg = "ffmpeg"
	}
	if c.Transcode.CacheMaxMB <= 0 {
		c.Transcode.CacheMaxMB = 4096
	}
	if c.Transcode.Concurrency <= 0 {
		c.Transcode.Concurrency = 1
	}
	c.Transcode.HWAccel = strings.ToLower(strings.TrimSpace(c.Transcode.HWAccel))
	if c.Transcode.HWAccel == "" {
		c.Transcode.HWAccel = "auto"
	}
	c.Transcode.VAAPIDevice = strings.TrimSpace(c.Transcode.VAAPIDevice)
	if c.Transcode.VAAPIDevice == "" {
		c.Transcode.VAAPIDevice = "/dev/dri/renderD128"
	}
	if c.Transcode.SegmentSeconds <= 0 {
		c.Transcode.SegmentSeconds = 4
	}
	if c.Transcode.SegmentSeconds < 2 {
		c.Transcode.SegmentSeconds = 2
	}
	if c.Transcode.SegmentSeconds > 10 {
		c.Transcode.SegmentSeconds = 10
	}
}

func validID(id string) bool {
	if id == "" {
		return false
	}
	for _, r := range id {
		if r == '_' || r == '-' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			continue
		}
		if r > 127 && !strings.ContainsRune(" \t\r\n/\\:*?\"<>|　", r) {
			continue
		}
		return false
	}
	return true
}

func (c *Config) Validate() []string {
	var errs []string
	if c.Server.Listen == "" || strings.ContainsAny(c.Server.Listen, " \n\r") {
		errs = append(errs, "server.listen 不合法")
	}
	if strings.Contains(c.Server.BaseURL, "..") {
		errs = append(errs, "server.base_url 不合法")
	}
	if strings.TrimSpace(c.Auth.Username) == "" {
		errs = append(errs, "auth.username 不能为空")
	}
	seen := map[string]bool{}
	for i, s := range c.Sources {
		if !validID(s.ID) {
			errs = append(errs, fmt.Sprintf("sources[%d].id 无效（只能用字母、数字、-、_）", i))
		} else if seen[s.ID] {
			errs = append(errs, fmt.Sprintf("sources[%d].id 重复: %s", i, s.ID))
		}
		seen[s.ID] = true
		if strings.TrimSpace(s.Path) == "" || strings.ContainsRune(s.Path, 0) {
			errs = append(errs, fmt.Sprintf("sources[%d].path 不能为空", i))
		}
	}
	seen = map[string]bool{}
	for i, t := range c.Targets {
		if !validID(t.ID) {
			errs = append(errs, fmt.Sprintf("targets[%d].id 无效", i))
		} else if seen[t.ID] {
			errs = append(errs, fmt.Sprintf("targets[%d].id 重复: %s", i, t.ID))
		}
		seen[t.ID] = true
		if strings.TrimSpace(t.Path) == "" || strings.ContainsRune(t.Path, 0) {
			errs = append(errs, fmt.Sprintf("targets[%d].path 不能为空", i))
		}
		if t.Mode != "move" && t.Mode != "copy" {
			errs = append(errs, fmt.Sprintf("targets[%d].mode 必须是 move 或 copy", i))
		}
		switch t.OnConflict {
		case "rename", "suffix", "skip", "overwrite":
		default:
			errs = append(errs, fmt.Sprintf("targets[%d].on_conflict 无效", i))
		}
		sample := map[string]any{
			"Stars": 4, "Tag": "tag", "Name": "name", "Original": "orig", "Ext": "mp4",
			"Date": "2026-01-01", "Duration": "01:00", "Width": 1920, "Height": 1080,
			"Index": 1, "Source": "main",
		}
		if _, err := RenderTemplate(t.Template, sample); err != nil {
			errs = append(errs, fmt.Sprintf("targets[%d].template 无效: %v", i, err))
		}
		if _, err := RenderSubdirTemplate(t.SubdirTemplate, sample); err != nil {
			errs = append(errs, fmt.Sprintf("targets[%d].subdir_template 无效: %v", i, err))
		}
	}
	if c.Organize.MinStars < 0 || c.Organize.MinStars > 5 {
		errs = append(errs, "organize.min_stars 必须在 0-5 之间")
	}
	if c.Playback.WatchedThreshold < 0 || c.Playback.WatchedThreshold > 1 {
		errs = append(errs, "playback.watched_threshold 必须在 0-1 之间")
	}
	if strings.TrimSpace(c.Scan.Interval) != "" && strings.TrimSpace(c.Scan.Interval) != "0" {
		if d, err := time.ParseDuration(c.Scan.Interval); err != nil || d < time.Minute {
			errs = append(errs, "scan.interval 必须是 0 或不小于 1m 的时长（如 1h）")
		}
	}
	switch c.UI.Theme {
	case "auto", "light", "dark":
	default:
		errs = append(errs, "ui.theme 必须是 auto、light 或 dark")
	}
	switch strings.ToLower(strings.TrimSpace(c.Transcode.HWAccel)) {
	case "", "auto", "vaapi", "none":
	default:
		errs = append(errs, "transcode.hwaccel 必须是 auto、vaapi 或 none")
	}
	return errs
}

// ResolvePath resolves a configured path relative to the config file directory.
func ResolvePath(configPath, p string) string {
	p = strings.TrimSpace(p)
	if filepath.IsAbs(p) {
		return filepath.Clean(p)
	}
	return filepath.Clean(filepath.Join(filepath.Dir(configPath), p))
}

func (c *Config) Source(id string) (Source, bool) {
	for _, s := range c.Sources {
		if s.ID == id {
			return s, true
		}
	}
	return Source{}, false
}

func (c *Config) Target(id string) (Target, bool) {
	for _, t := range c.Targets {
		if t.ID == id {
			return t, true
		}
	}
	return Target{}, false
}
