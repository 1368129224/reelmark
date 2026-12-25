// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package config

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"time"

	"github.com/pelletier/go-toml/v2"
)

func filepathDir(p string) string { return filepath.Dir(p) }

// Save writes a fresh TOML document using the default commented template where present.
func Save(path string, cfg *Config) error {
	if cfg == nil {
		return errors.New("nil config")
	}
	text := defaultConfigText
	if b, err := os.ReadFile(path); err == nil { // #nosec G304
		text = string(b)
	}
	updates, err := configUpdates(cfg)
	if err != nil {
		return err
	}
	for _, u := range updates {
		text = setTOMLValue(text, u.section, u.key, u.value)
	}
	text = replaceArrayTables(text, "sources", cfg.Sources)
	text = replaceArrayTables(text, "targets", cfg.Targets)
	return atomicWrite(path, []byte(text), 0o600)
}

type update struct{ section, key, value string }

func configUpdates(c *Config) ([]update, error) {
	v := reflect.ValueOf(*c)
	t := v.Type()
	var out []update
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		section := tomlName(f)
		if section == "" || f.Type.Kind() == reflect.Slice {
			continue
		}
		fv := v.Field(i)
		if f.Type.Kind() == reflect.Struct {
			for j := 0; j < fv.NumField(); j++ {
				key := tomlName(fv.Type().Field(j))
				if key == "" {
					continue
				}
				val, err := encodeValue(fv.Field(j).Interface())
				if err != nil {
					return nil, err
				}
				out = append(out, update{section, key, val})
			}
		} else {
			val, err := encodeValue(fv.Interface())
			if err != nil {
				return nil, err
			}
			out = append(out, update{"", section, val})
		}
	}
	return out, nil
}

func tomlName(f reflect.StructField) string {
	tag := f.Tag.Get("toml")
	if tag == "-" {
		return ""
	}
	name, _, _ := strings.Cut(tag, ",")
	if name == "" {
		return f.Name
	}
	return name
}

func encodeValue(v any) (string, error) {
	if d, ok := v.(time.Duration); ok {
		v = d.String()
	}
	b, err := toml.Marshal(map[string]any{"v": v})
	if err != nil {
		return "", err
	}
	s := strings.TrimSpace(string(b))
	_, val, ok := strings.Cut(s, "=")
	if !ok {
		return "", fmt.Errorf("unexpected TOML encoding %q", s)
	}
	return strings.TrimSpace(val), nil
}

var headerRe = regexp.MustCompile(`^\s*\[([^\[\]]+)\]\s*(?:#.*)?$`)
var arrayHeaderRe = regexp.MustCompile(`^\s*\[\[([^\[\]]+)\]\]\s*(?:#.*)?$`)

func sectionRange(lines []string, section string) (int, int) {
	if section == "" {
		for i, l := range lines {
			if headerRe.MatchString(l) || arrayHeaderRe.MatchString(l) {
				return 0, i
			}
		}
		return 0, len(lines)
	}
	start := -1
	for i, l := range lines {
		if m := headerRe.FindStringSubmatch(l); m != nil {
			if m[1] == section {
				start = i
				continue
			}
			if start >= 0 {
				return start + 1, i
			}
		} else if arrayHeaderRe.MatchString(l) && start >= 0 {
			return start + 1, i
		}
	}
	if start >= 0 {
		return start + 1, len(lines)
	}
	return len(lines), len(lines)
}

func setTOMLValue(doc, section, key, value string) string {
	lines := strings.Split(doc, "\n")
	start, end := sectionRange(lines, section)
	keyRe := regexp.MustCompile(`^(\s*)` + regexp.QuoteMeta(key) + `(\s*)=(.*)$`)
	for i := start; i < end; i++ {
		m := keyRe.FindStringSubmatch(lines[i])
		if m == nil {
			continue
		}
		col := len(m[1]) + len(key) + len(m[2]) + 1
		last, trailing := valueEnd(lines, i, col)
		if valuesEqual(valueText(lines, i, last, col), value) {
			return doc
		}
		lines[i] = m[1] + key + " = " + value + trailing
		if last > i {
			lines = append(lines[:i+1], lines[last+1:]...)
		}
		return strings.Join(lines, "\n")
	}
	pair := key + " = " + value
	if section != "" && !hasSection(lines, section) {
		out := strings.TrimRight(strings.Join(lines, "\n"), "\n")
		if out != "" {
			out += "\n\n"
		}
		return out + "[" + section + "]\n" + pair + "\n"
	}
	idx := end
	for idx > start && strings.TrimSpace(lines[idx-1]) == "" {
		idx--
	}
	lines = append(lines, "")
	copy(lines[idx+1:], lines[idx:])
	lines[idx] = pair
	return strings.Join(lines, "\n")
}

func hasSection(lines []string, section string) bool {
	for _, l := range lines {
		if m := headerRe.FindStringSubmatch(l); m != nil && m[1] == section {
			return true
		}
	}
	return false
}

func valueText(lines []string, start, last, col int) string {
	parts := []string{lines[start][min(col, len(lines[start])):]}
	if last > start {
		parts = append(parts, lines[start+1:last+1]...)
	}
	return strings.Join(parts, "\n")
}

func valuesEqual(a, b string) bool {
	var pa, pb map[string]any
	if toml.Unmarshal([]byte("v = "+a), &pa) != nil || toml.Unmarshal([]byte("v = "+b), &pb) != nil {
		return false
	}
	return reflect.DeepEqual(pa["v"], pb["v"])
}

func valueEnd(lines []string, start, col int) (int, string) {
	depth := 0
	quote := ""
	started := false
	for i := start; i < len(lines); i++ {
		line := lines[i]
		j := 0
		if i == start {
			j = min(col, len(line))
		}
		for j < len(line) {
			c := line[j]
			if quote != "" {
				if quote == `"""` || quote == `'''` {
					if strings.HasPrefix(line[j:], quote) {
						j += 3
						quote = ""
						continue
					}
					if quote == `"""` && c == '\\' {
						j += 2
						continue
					}
				} else if quote == `"` && c == '\\' {
					j += 2
					continue
				} else if string(c) == quote {
					quote = ""
				}
				j++
				continue
			}
			switch c {
			case ' ', '\t':
				j++
			case '"', '\'':
				started = true
				if strings.HasPrefix(line[j:], `"""`) || strings.HasPrefix(line[j:], `'''`) {
					quote = line[j : j+3]
					j += 3
				} else {
					quote = string(c)
					j++
				}
			case '[', '{':
				started = true
				depth++
				j++
			case ']', '}':
				depth--
				j++
			case '#':
				if depth <= 0 {
					if i == start {
						return i, "  " + line[j:]
					}
					return i, ""
				}
				j = len(line)
			default:
				started = true
				j++
			}
		}
		if started && quote == "" && depth <= 0 {
			return i, ""
		}
	}
	return len(lines) - 1, ""
}

// replaceArrayTables replaces only [[sources]] or [[targets]] blocks. If their
// parsed value did not change, every byte (including comments) is kept untouched.
func replaceArrayTables(doc, name string, items any) string {
	currentText := doc
	for _, line := range strings.Split(doc, "\n") {
		_ = line
	}
	var parsed struct {
		Sources []Source `toml:"sources"`
		Targets []Target `toml:"targets"`
	}
	if toml.Unmarshal([]byte(currentText), &parsed) == nil {
		if name == "sources" && reflect.DeepEqual(parsed.Sources, items) && len(items.([]Source)) > 0 && strings.Contains(currentText, "[[sources]]") {
			return doc
		}
		if name == "targets" && reflect.DeepEqual(parsed.Targets, items) && len(items.([]Target)) > 0 && strings.Contains(currentText, "[[targets]]") {
			return doc
		}
	}

	lines := strings.Split(doc, "\n")
	var blocks [][2]int
	for i := 0; i < len(lines); {
		m := arrayHeaderRe.FindStringSubmatch(lines[i])
		if m == nil || m[1] != name {
			i++
			continue
		}
		start := i
		i++
		for i < len(lines) && !headerRe.MatchString(lines[i]) && !arrayHeaderRe.MatchString(lines[i]) {
			i++
		}
		end := i
		for end > start+1 && strings.TrimSpace(lines[end-1]) == "" {
			end--
		}
		blocks = append(blocks, [2]int{start, end})
	}
	newBlock := renderArrayTables(name, items)
	if len(blocks) == 0 {
		if newBlock == "" {
			return doc
		}
		out := strings.TrimRight(doc, "\n")
		return out + "\n\n" + newBlock
	}
	first, last := blocks[0][0], blocks[len(blocks)-1][1]
	rest := append([]string{}, lines[first:last]...)
	if newBlock != "" {
		rest = strings.Split(strings.TrimRight(newBlock, "\n"), "\n")
	}
	out := append([]string{}, lines[:first]...)
	out = append(out, rest...)
	out = append(out, lines[last:]...)
	return strings.Join(out, "\n")
}

func renderArrayTables(name string, items any) string {
	v := reflect.ValueOf(items)
	if v.Kind() != reflect.Slice || v.Len() == 0 {
		return ""
	}
	var b bytes.Buffer
	for i := 0; i < v.Len(); i++ {
		if i > 0 {
			b.WriteByte('\n')
		}
		fmt.Fprintf(&b, "[[%s]]\n", name)
		item := v.Index(i)
		for j := 0; j < item.NumField(); j++ {
			key := tomlName(item.Type().Field(j))
			val, _ := encodeValue(item.Field(j).Interface())
			fmt.Fprintf(&b, "%s = %s\n", key, val)
		}
	}
	return b.String()
}

func atomicWrite(path string, data []byte, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".reelmark-config-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer func() { _ = os.Remove(tmp) }()
	if err := f.Chmod(mode); err != nil {
		_ = f.Close()
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

const defaultConfigText = `# reelmark configuration
[server]
listen = "0.0.0.0:8099"
base_url = ""
trust_proxy = false

[auth]
username = "admin"
password_hash = ""

[organize]
default_target = ""
require_watched = true
min_stars = 1
keep_organized_in_list = true
confirm_organize = true

[playback]
watched_threshold = 0.9
save_progress = true
reset_progress_on_unwatch = true

[scan]
on_start = true
interval = "0"
follow_symlinks = false
extra_ext = []

[ui]
confirm_delete = true
theme = "auto"

[transcode]
enabled = false
ffmpeg = "ffmpeg"
cache_max_mb = 4096
concurrency = 1
`
