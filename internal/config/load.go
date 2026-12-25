// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package config

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

func Load(path string) (*Config, error) {
	b, err := os.ReadFile(path) // #nosec G304 -- operator-configured path
	if err != nil {
		return nil, err
	}
	return Parse(b)
}

func Parse(b []byte) (*Config, error) {
	c := Default()
	if err := toml.Unmarshal(b, c); err != nil {
		return nil, fmt.Errorf("解析 TOML 失败: %w", err)
	}
	c.Normalize()
	if errs := c.Validate(); len(errs) > 0 {
		return nil, errors.New(strings.Join(errs, "; "))
	}
	return c, nil
}

// LoadOrCreate loads path, or writes a default config there. A password can be
// supplied to populate password_hash on initial creation.
func LoadOrCreate(path string) (*Config, error) {
	c, err := Load(path)
	if err == nil {
		return c, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if err := os.MkdirAll(strings.TrimSpace(filepathDir(path)), 0o700); err != nil {
		return nil, err
	}
	c = Default()
	if err := Save(path, c); err != nil {
		return nil, err
	}
	return c, nil
}
