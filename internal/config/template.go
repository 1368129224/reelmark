// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package config

import (
	"fmt"
	"strings"
	"text/template"
	"time"
	"unicode/utf8"
)

func templateFuncs() template.FuncMap {
	return template.FuncMap{
		"pad": func(n int, v any) string {
			s := fmt.Sprint(v)
			for len([]rune(s)) < n {
				s = "0" + s
			}
			return s
		},
		"trunc": func(n int, v any) string {
			s := fmt.Sprint(v)
			r := []rune(s)
			if n >= 0 && len(r) > n {
				return string(r[:n])
			}
			return s
		},
		"lower":    strings.ToLower,
		"upper":    strings.ToUpper,
		"now":      func() string { return time.Now().Format("2006-01-02") },
		"date":     func(layout string) string { return time.Now().Format(layout) },
		"sanitize": sanitizeSegment,
	}
}

// sanitizeSegment is shared with naming without an import cycle; naming's template
// data path performs a second full sanitation pass.
func sanitizeSegment(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 || r == '\ufeff' || strings.ContainsRune(`/\:*?"<>|`, r) {
			return -1
		}
		return r
	}, s)
	s = strings.Trim(s, " .")
	if len(s) > 200 {
		s = s[:200]
		for !utf8.ValidString(s) {
			s = s[:len(s)-1]
		}
	}
	if s == "" {
		return "_"
	}
	return s
}

func ParseTemplate(tpl string) (*template.Template, error) {
	if strings.TrimSpace(tpl) == "" {
		tpl = DefaultTemplate
	}
	return template.New("organize").Option("missingkey=error").Funcs(templateFuncs()).Parse(tpl)
}

func ParseTemplateAllowEmpty(tpl string) (*template.Template, error) {
	return template.New("organize-subdir").Option("missingkey=error").Funcs(templateFuncs()).Parse(tpl)
}

func RenderTemplate(tpl string, data map[string]any) (string, error) {
	t, err := ParseTemplate(tpl)
	if err != nil {
		return "", fmt.Errorf("模板语法错误: %w", err)
	}
	var b strings.Builder
	if err := t.Execute(&b, data); err != nil {
		return "", fmt.Errorf("模板渲染失败: %w", err)
	}
	return strings.TrimSpace(b.String()), nil
}

func RenderSubdirTemplate(tpl string, data map[string]any) (string, error) {
	if strings.TrimSpace(tpl) == "" {
		return "", nil
	}
	t, err := ParseTemplateAllowEmpty(tpl)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	if err := t.Execute(&b, data); err != nil {
		return "", err
	}
	return strings.TrimSpace(b.String()), nil
}
