package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
)

type config struct {
	Dir     string `toml:"dir"`
	Backup  string `toml:"backup"`
	Keep    int    `toml:"keep"`
	Rules   string `toml:"rules"`
	Protect string `toml:"protect"`
}

// loadConfig は config.toml を読む。無ければ初期値のまま。
// パスは ~/ 展開し、相対パスは config.toml のある場所が基準。
func loadConfig(path, home string) (config, error) {
	c := config{
		Dir:     "", // 必須。config.toml か -dir で指定
		Backup:  "~/.local/share/yure",
		Keep:    5,
		Rules:   "replace_list",
		Protect: "protect_list",
	}
	md, err := toml.DecodeFile(path, &c)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return c, err
	}
	if u := md.Undecoded(); len(u) > 0 {
		return c, fmt.Errorf("不明なキー: %v", u)
	}
	for _, p := range []*string{&c.Dir, &c.Backup, &c.Rules, &c.Protect} {
		if rest, ok := strings.CutPrefix(*p, "~/"); ok {
			*p = filepath.Join(home, rest)
		} else if *p != "" && !filepath.IsAbs(*p) {
			*p = filepath.Join(filepath.Dir(path), *p)
		}
	}
	if _, err := os.Stat(c.Protect); errors.Is(err, fs.ErrNotExist) {
		c.Protect = "" // 保護語ファイルは任意
	}
	return c, nil
}
