// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/1368129224/reelmark/internal/config"
	"github.com/1368129224/reelmark/internal/naming"
)

func cloneConfig(c *config.Config) *config.Config {
	n := *c
	n.Server.CORSOrigins = append([]string{}, c.Server.CORSOrigins...)
	n.Sources = make([]config.Source, len(c.Sources))
	for i, s := range c.Sources {
		s.Exclude = append([]string{}, s.Exclude...)
		n.Sources[i] = s
	}
	n.Targets = append([]config.Target{}, c.Targets...)
	n.Scan.ExtraExt = append([]string{}, c.Scan.ExtraExt...)
	return &n
}

// SanitisedConfig returns a deep copy with secrets removed for the API.
func (s *Server) SanitisedConfig() *config.Config {
	c := cloneConfig(s.Config())
	c.Auth.PasswordHash = ""
	return c
}

func (s *Server) handleSettingsGet(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"config":     s.SanitisedConfig(),
		"host_paths": s.resolveHostPaths(),
	})
}

// resolveHostPaths maps configured container paths to host paths via mountinfo.
type hostPathInfo struct {
	Container string `json:"container"`
	Host      string `json:"host"`
}

func (s *Server) resolveHostPaths() map[string]hostPathInfo {
	mounts := hostMounts()
	out := map[string]hostPathInfo{}
	for _, src := range s.Config().Sources {
		p := config.ResolvePath(s.opts.ConfigPath, src.Path)
		if hp := hostPathFor(p, mounts); hp != "" {
			out["source:"+src.ID] = hostPathInfo{Container: p, Host: hp}
		}
	}
	for _, tgt := range s.Config().Targets {
		p := config.ResolvePath(s.opts.ConfigPath, tgt.Path)
		if hp := hostPathFor(p, mounts); hp != "" {
			out["target:"+tgt.ID] = hostPathInfo{Container: p, Host: hp}
		}
	}
	return out
}

func (s *Server) mergeSettings(body []byte) (*config.Config, error) {
	next := cloneConfig(s.Config())
	if err := json.Unmarshal(body, next); err != nil {
		return nil, fmt.Errorf("配置 JSON 格式错误: %w", err)
	}
	// Password hash never comes from PUT settings; it has its own verified endpoint.
	next.Auth.PasswordHash = s.Config().Auth.PasswordHash
	next.Normalize()
	if errs := next.Validate(); len(errs) > 0 {
		return nil, fmt.Errorf("%s", strings.Join(errs, "；"))
	}
	return next, nil
}

func changedEnabledSources(prev, next []config.Source) []string {
	oldByID := make(map[string]config.Source, len(prev))
	for _, src := range prev {
		oldByID[src.ID] = src
	}
	var changed []string
	for _, src := range next {
		if !src.Enabled {
			continue
		}
		old, exists := oldByID[src.ID]
		if !exists || !old.Enabled || old.Path != src.Path {
			changed = append(changed, src.ID)
		}
	}
	return changed
}

func (s *Server) handleSettingsPut(w http.ResponseWriter, r *http.Request) {
	b, err := readLimitedBody(w, r, 4<<20)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "请求过大或读取失败"})
		return
	}
	prev := s.Config()
	next, err := s.mergeSettings(b)
	if err != nil {
		errs := strings.Split(err.Error(), "；")
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "errors": errs, "error": strings.Join(errs, "；")})
		return
	}
	if err := s.SaveConfig(next); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	scanTriggered := false
	if changed := changedEnabledSources(prev.Sources, next.Sources); len(changed) > 0 {
		targetSource := ""
		if len(changed) == 1 {
			targetSource = changed[0]
		}
		if _, scanErr := s.scanner.Trigger(next.Sources, s.baseDir, targetSource, next.Scan, next.Scan.FollowSymlinks); scanErr == nil {
			scanTriggered = true
		}
	}
	s.setSession(w, r) // keep session valid if username was changed
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "reloaded": true, "scan_triggered": scanTriggered})
}

func (s *Server) handleSettingsValidate(w http.ResponseWriter, r *http.Request) {
	b, err := readLimitedBody(w, r, 4<<20)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "errors": []string{"请求过大"}})
		return
	}
	_, err = s.mergeSettings(b)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "errors": strings.Split(err.Error(), "；")})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "errors": []string{}})
}

func (s *Server) handlePreviewName(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Template       string `json:"template"`
		SubdirTemplate string `json:"subdir_template"`
		TargetID       string `json:"target_id"`
		Subdir         string `json:"subdir"`
		Stars          *int   `json:"stars"`
		Tag            string `json:"tag"`
		Name           string `json:"name"`
		Ext            string `json:"ext"`
		Suffix         bool   `json:"suffix"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "请求格式错误"})
		return
	}
	root := ""
	if body.TargetID != "" {
		if t, ok := s.Config().Target(body.TargetID); ok {
			if body.Template == "" {
				body.Template = t.Template
			}
			if body.SubdirTemplate == "" {
				body.SubdirTemplate = t.SubdirTemplate
			}
			root = configTargetPath(s.opts.ConfigPath, t.Path)
		}
	}
	stars := 4
	if body.Stars != nil {
		stars = *body.Stars
		if stars < 0 || stars > 5 {
			stars = 4
		}
	}
	rawTag := strings.TrimSpace(body.Tag)
	if rawTag == "" {
		rawTag = "未分类"
	}
	rawName := strings.TrimSpace(body.Name)
	if rawName == "" {
		rawName = "标题"
	}
	if body.Ext == "" {
		body.Ext = "mp4"
	}
	ext := body.Ext
	if !strings.HasPrefix(ext, ".") {
		ext = "." + ext
	}
	now := timeNow()
	cleanTag := naming.Sanitize(rawTag)
	cleanName := naming.Sanitize(rawName)
	data := naming.TemplateData(stars, cleanTag+"/"+cleanName+ext, 0, 0, 0, 1, "main", now)
	data["Tag"] = cleanTag
	data["RawTag"] = rawTag
	data["Name"] = cleanName
	data["RawName"] = rawName
	if body.Suffix {
		data["Name"] = cleanName + "-xxxxxx"
	}
	raw, err := config.RenderTemplate(body.Template, data)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	name := naming.Sanitize(raw)
	if !strings.EqualFold(filepath.Ext(name), ext) {
		name += ext
	}
	sub, err := config.RenderSubdirTemplate(body.SubdirTemplate, data)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	sub, err = naming.SanitizeSubdir(sub)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "子目录不合法"})
		return
	}
	extra, err := naming.SanitizeSubdir(body.Subdir)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "子目录不合法"})
		return
	}
	// Same order as the organise engine: target root → sub-directory template → extra sub-directory → file name.
	full := name
	if extra != "" {
		full = filepath.ToSlash(extra) + "/" + full
	}
	if sub != "" {
		full = filepath.ToSlash(sub) + "/" + full
	}
	out := map[string]any{"name": name, "path": full, "subdir": sub, "extra_subdir": extra}
	if root != "" {
		out["root"] = root
		out["abs"] = filepath.ToSlash(filepath.Join(root, full))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleTestPaths(w http.ResponseWriter, r *http.Request) {
	b, _ := readLimitedBody(w, r, 4<<20)
	next := cloneConfig(s.Config())
	_ = json.Unmarshal(b, next)
	type result struct {
		ID      string `json:"id"`
		Kind    string `json:"kind"`
		Path    string `json:"path"`
		OK      bool   `json:"ok"`
		Message string `json:"message"`
	}
	results := []result{}
	mounts := hostMounts()
	for _, src := range next.Sources {
		p := config.ResolvePath(s.opts.ConfigPath, src.Path)
		st, err := os.Stat(p)
		ok := err == nil && st.IsDir()
		msg := "可读目录正常"
		if !ok {
			if err != nil {
				msg = err.Error()
			} else {
				msg = "不是目录"
			}
		}
		if hp := hostPathFor(p, mounts); hp != "" {
			msg += " · 宿主机：" + hp
		}
		results = append(results, result{src.ID, "source", p, ok, msg})
	}
	for _, t := range next.Targets {
		p := config.ResolvePath(s.opts.ConfigPath, t.Path)
		ok := true
		msg := "目标目录可写"
		if err := os.MkdirAll(p, 0o700); err != nil {
			ok = false
			msg = err.Error()
		}
		if ok {
			f, err := os.CreateTemp(p, ".reelmark-write-test-*")
			if err != nil {
				ok = false
				msg = "不可写: " + err.Error()
			} else {
				tmp := f.Name()
				_ = f.Close()
				_ = os.Remove(tmp)
			}
		}
		if hp := hostPathFor(p, mounts); hp != "" {
			msg += " · 宿主机：" + hp
		}
		results = append(results, result{t.ID, "target", p, ok, msg})
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": results})
}

func readLimitedBody(w http.ResponseWriter, r *http.Request, max int64) ([]byte, error) {
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, max))
	return b, err
}

var timeNow = func() time.Time { return time.Now() }
