// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package naming

import (
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/1368129224/reelmark/internal/config"
)

var telegramPrefix = regexp.MustCompile(`^-?\d+_\d+_(?:\d+_?)?`)
var dupSuffix = regexp.MustCompile(`\s*\(\d+\)$`)

func DefaultName(fileName string) string {
	stem := strings.TrimSuffix(fileName, filepath.Ext(fileName))
	stem = telegramPrefix.ReplaceAllString(stem, "")
	stem = dupSuffix.ReplaceAllString(stem, "")
	stem = strings.TrimSpace(stem)
	if stem == "" {
		return "未命名"
	}
	return stem
}

func DefaultTag(relPath string) string {
	d := path.Dir(filepath.ToSlash(relPath))
	if d == "." || d == "/" || d == "" {
		return "未分类"
	}
	parts := strings.Split(strings.Trim(d, "/"), "/")
	return parts[len(parts)-1]
}

func FormatDuration(sec float64) string {
	if sec <= 0 {
		return ""
	}
	s := int(sec + 0.5)
	return fmt.Sprintf("%02d:%02d", s/60, s%60)
}

// TemplateData builds the template context documented in docs/architecture.md.
func TemplateData(stars int, relPath string, duration float64, width, height, index int, sourceID string, now time.Time) map[string]any {
	file := path.Base(relPath)
	ext := strings.TrimPrefix(strings.ToLower(path.Ext(file)), ".")
	tag := DefaultTag(relPath)
	name := DefaultName(file)
	return map[string]any{
		"Stars": stars, "Tag": tag, "Name": name, "Original": strings.TrimSuffix(file, path.Ext(file)),
		"Ext": ext, "Date": now.Format("2006-01-02"), "Duration": FormatDuration(duration),
		"Width": width, "Height": height, "Index": index, "Source": sourceID,
		"RawTag": tag, "RawName": name,
	}
}

// BuildTarget renders a file name and optional subdirectory safely under root.
func BuildTarget(root, tpl, subTpl string, data map[string]any, ext string) (dstDir, name string, err error) {
	raw, err := config.RenderTemplate(tpl, data)
	if err != nil {
		return "", "", err
	}
	raw = Sanitize(raw)
	if raw == "" {
		return "", "", fmt.Errorf("文件名为空")
	}
	if ext != "" && !strings.EqualFold(filepath.Ext(raw), ext) {
		raw += ext
	}
	sub, err := config.RenderSubdirTemplate(subTpl, data)
	if err != nil {
		return "", "", err
	}
	sub, err = SanitizeSubdir(sub)
	if err != nil {
		return "", "", err
	}
	dir := root
	if sub != "" {
		dir, err = SafeJoin(root, sub)
		if err != nil {
			return "", "", err
		}
	}
	return dir, raw, nil
}
