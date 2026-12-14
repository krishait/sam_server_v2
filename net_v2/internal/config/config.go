// Package config loads dbserver configuration from db.yaml or legacy gamesys.conf INI files.
package config

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"samnet/internal/gslog"
)

type Config struct {
	ClusterID       int32  `yaml:"cluster_id"`
	GameID          int32  `yaml:"game_id"`
	LocalID         int32  `yaml:"local_id"`
	Listen          string `yaml:"listen"`
	AdminListen     string `yaml:"admin_listen"`
	AdminPass       string `yaml:"admin_pass"`
	DBPath          string `yaml:"db_path"`
	DataDir         string `yaml:"data_dir"`
	ActTempl        string `yaml:"act_templ"` // act_templ.txt of the original gamedb (pay activities)
	BackupDir        string `yaml:"backup_dir"`
	DefaultRolesSeed string `yaml:"default_roles_seed"`
	MaxFrameBytes    uint32 `yaml:"max_frame_bytes"`
	DelRoleTimeout  int32  `yaml:"delrole_timeout"`
	ForbidTradeCash int32  `yaml:"forbid_trade_cash"`
	LogFile         string `yaml:"log_file"`
	LogLevel        string `yaml:"log_level"`

	QueryListen   string `yaml:"query_listen"`
	QueryNameFile string `yaml:"query_name_file"`
	QueryDataFile string `yaml:"query_data_file"`
	QueryPageSize int    `yaml:"query_page_size"`

	GateConf string `yaml:"gate_conf"`
	GateIDs  []int  `yaml:"gate_ids"`

	CtrlConf    string `yaml:"ctrl_conf"`
	CtrlExtConf string `yaml:"ctrlext_conf"`

	// GSLog is the journal of player<->gs commands seen by the gate.
	GSLog gslog.Config `yaml:"gslog"`
}

func Default() Config {
	return Config{
		ClusterID:       2,
		GameID:          520038,
		LocalID:         3,
		Listen:          "127.0.0.1:31400",
		AdminListen:     "127.0.0.1:31403",
		DBPath:          "data/db.sqlite",
		BackupDir:       "data/backups",
		MaxFrameBytes:   16 << 20,
		DelRoleTimeout:  604800,
		ForbidTradeCash: 50,
		LogLevel:        "info",
		QueryListen:     "127.0.0.1:31600",
		QueryPageSize:   18,
	}
}

func LoadYAML(path string) (Config, error) {
	cfg := Default()
	b, err := os.ReadFile(path)
	if err != nil {
		return cfg, err
	}
	if err := yaml.Unmarshal(b, &cfg); err != nil {
		return cfg, err
	}
	return cfg, nil
}

// LoadINI parses a legacy GNET gamesys.conf file ([DBServer], [Role], [Forbid]).
func LoadINI(path string) (Config, error) {
	cfg := Default()
	f, err := os.Open(path)
	if err != nil {
		return cfg, err
	}
	defer f.Close()

	section := ""
	host := "0.0.0.0"
	port := 31400

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.TrimSpace(line[1 : len(line)-1])
			continue
		}
		eq := strings.IndexByte(line, '=')
		if eq < 0 {
			continue
		}
		k := strings.TrimSpace(line[:eq])
		v := strings.TrimSpace(line[eq+1:])
		switch section {
		case "DBServer":
			switch k {
			case "cluster_id":
				if n, err := strconv.Atoi(v); err == nil {
					cfg.ClusterID = int32(n)
				}
			case "game_id":
				if n, err := strconv.Atoi(v); err == nil {
					cfg.GameID = int32(n)
				}
			case "local_id":
				if n, err := strconv.Atoi(v); err == nil {
					cfg.LocalID = int32(n)
				}
			case "port":
				if n, err := strconv.Atoi(v); err == nil {
					port = n
				}
			case "address":
				host = v
			case "act_templ":
				cfg.ActTempl = v
			}
		case "Role":
			if k == "delrole_timeout" {
				if n, err := strconv.Atoi(v); err == nil {
					cfg.DelRoleTimeout = int32(n)
				}
			}
		case "Forbid":
			if k == "forbid_trade_cash" {
				if n, err := strconv.Atoi(v); err == nil {
					cfg.ForbidTradeCash = int32(n)
				}
			}
		}
	}
	if err := sc.Err(); err != nil {
		return cfg, err
	}
	cfg.Listen = fmt.Sprintf("%s:%d", host, port)
	return cfg, nil
}
