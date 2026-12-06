package logd

import (
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Listen       string `yaml:"listen"`         // LogClient of gs/ctrl/gate/db connects here (11000)
	MaxFrameSize uint32 `yaml:"max_frame_size"` // bytes
	LogPath      string `yaml:"log_path"`       // <log_path>/<YYYY-MM-DD>/<file>.log
	// Lowest syslog level written for levels 0..7 (panic..debug): err, warning, notice, info, debug.
	// stat, chat and bi records are always written.
	Threshold string            `yaml:"threshold"`
	Files     map[string]string `yaml:"files"` // category -> file name (without .log)

	Retention struct {
		KeepDays          int `yaml:"keep_days"`           // delete day folders older than this
		CompressAfterDays int `yaml:"compress_after_days"` // gzip finished days older than this (0 = never)
		MaxTotalMB        int `yaml:"max_total_mb"`        // delete oldest days while the total is above this (0 = no limit)
		MaxFileMBPerDay   int `yaml:"max_file_mb_per_day"` // stop writing one file for the rest of the day above this (0 = no limit)
		MinFreeMB         int `yaml:"min_free_mb"`         // below this free disk space only err/chat/format are written
	} `yaml:"retention"`

	Web struct {
		Listen   string `yaml:"listen"`
		User     string `yaml:"user"`
		Password string `yaml:"password"`
	} `yaml:"web"`

	Log struct {
		File  string `yaml:"file"`
		MaxMB int    `yaml:"max_mb"`
		Keep  int    `yaml:"keep"`
	} `yaml:"log"`

	path string
}

func Default() *Config {
	c := &Config{Listen: "127.0.0.1:11000", MaxFrameSize: 1 << 21, LogPath: "/export/logs", Threshold: "info"}
	c.Files = map[string]string{"err": "err", "info": "info", "format": "formatlog", "debug": "trace", "stat": "stat",
		"chat": "chat", "bi": "bi", "bi_ex": "bi_ex"}
	c.Retention.KeepDays = 30
	c.Retention.CompressAfterDays = 1
	c.Retention.MaxTotalMB = 20 * 1024
	c.Retention.MaxFileMBPerDay = 2048
	c.Retention.MinFreeMB = 2048
	c.Web.Listen = "127.0.0.1:11003"
	c.Web.User = "admin"
	c.Log.File = "./logd.log"
	c.Log.MaxMB = 10
	c.Log.Keep = 5
	return c
}

func Load(path string) (*Config, error) {
	c := Default()
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	files := c.Files
	c.Files = nil
	if err := yaml.Unmarshal(b, c); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	for k, v := range files { // keep defaults for categories the file does not name
		if _, ok := c.Files[k]; !ok {
			if c.Files == nil {
				c.Files = map[string]string{}
			}
			c.Files[k] = v
		}
	}
	c.path = path
	if _, ok := levelByName[c.Threshold]; !ok {
		return nil, fmt.Errorf("%s: threshold must be one of err, warning, notice, info, debug", path)
	}
	if c.Web.Listen != "" && (c.Web.Password == "" || c.Web.Password == "change-me") {
		return nil, fmt.Errorf("%s: set web.password (or leave web.listen empty)", path)
	}
	return c, nil
}

func (c *Config) Rel(p string) string {
	if p == "" || filepath.IsAbs(p) || c.path == "" {
		return p
	}
	return filepath.Join(filepath.Dir(c.path), p)
}

var levelByName = map[string]int32{"err": 4, "warning": 4, "notice": 5, "info": 6, "debug": 7}
