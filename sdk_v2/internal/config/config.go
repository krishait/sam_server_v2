package config

import (
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

type Config struct {
	GNet struct {
		Listen       string `yaml:"listen"`
		MaxFrameSize uint32 `yaml:"max_frame_size"`
	} `yaml:"gnet"`

	Notify struct {
		Listen string `yaml:"listen"`
		// Paths that accept the Longtu-style charge notification (the site posts to /longtu/chargenotify).
		Paths []string `yaml:"paths"`
		// Only these source IPs may post notifications. Empty list = anyone (not recommended).
		AllowIPs []string `yaml:"allow_ips"`
		// If set, requests must carry sign = hex(HMAC-SHA256(secret, "k1=v1&k2=v2..." sorted, without sign)).
		HMACSecret string `yaml:"hmac_secret"`
	} `yaml:"notify"`

	Admin struct {
		Listen   string `yaml:"listen"`
		User     string `yaml:"user"`
		Password string `yaml:"password"`
	} `yaml:"admin"`

	DB            string `yaml:"db"`
	ChargeXML     string `yaml:"charge_xml"`
	FuncSwitchXML string `yaml:"funcswitch_xml"`
	// Send funcswitch.xml (as the old billing's group map, internal/funcswitch) to ctrl after it announces itself
	// and after a reload. ctrl uses the group named by gamesys.conf func_switch_group.
	SendFuncSwitch bool `yaml:"send_funcswitch"`

	Clusters map[int32]string `yaml:"clusters"`
	// Orders for an alias cluster are delivered as the target cluster (e.g. 3: 1).
	ClusterAlias map[int32]int32 `yaml:"cluster_alias"`
	// Accept orders for clusters not listed in "clusters" (old behaviour). If false they get code 7 CLUSTERID ERROR.
	AcceptUnknownClusters bool `yaml:"accept_unknown_clusters"`

	Delivery struct {
		RetrySeconds int `yaml:"retry_seconds"` // resend an unanswered AddCash after this
		MaxAttempts  int `yaml:"max_attempts"`  // errors from the game before an order needs attention
	} `yaml:"delivery"`

	Log struct {
		File  string `yaml:"file"`
		MaxMB int    `yaml:"max_mb"`
		Keep  int    `yaml:"keep"`
		Debug bool   `yaml:"debug"`
	} `yaml:"log"`

	GiftCards struct {
		Enabled bool `yaml:"enabled"`
	} `yaml:"giftcards"`

	path string
}

func Default() *Config {
	c := &Config{}
	c.GNet.Listen = "0.0.0.0:10001"
	c.GNet.MaxFrameSize = 1 << 20
	c.Notify.Listen = "0.0.0.0:10002"
	c.Notify.Paths = []string{"/longtu/chargenotify"}
	c.Notify.AllowIPs = []string{"127.0.0.1"}
	c.Admin.Listen = "127.0.0.1:10003"
	c.Admin.User = "admin"
	c.DB = "./data/billing.db"
	c.ChargeXML = "./Charge.xml"
	c.FuncSwitchXML = "./funcswitch.xml"
	c.AcceptUnknownClusters = true
	c.Delivery.RetrySeconds = 30
	c.Delivery.MaxAttempts = 20
	c.Log.File = "./logs/billing.log"
	c.Log.MaxMB = 20
	c.Log.Keep = 10
	return c
}

func Load(path string) (*Config, error) {
	c := Default()
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if err := yaml.Unmarshal(b, c); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	c.path = path
	if c.Admin.Password == "" || c.Admin.Password == "change-me" {
		return nil, fmt.Errorf("%s: set admin.password", path)
	}
	if c.Delivery.RetrySeconds < 5 {
		c.Delivery.RetrySeconds = 5
	}
	if c.Delivery.MaxAttempts < 1 {
		c.Delivery.MaxAttempts = 1
	}
	return c, nil
}

// Rel resolves a path from the config relative to the config file's folder.
func (c *Config) Rel(p string) string {
	if p == "" || filepath.IsAbs(p) || c.path == "" {
		return p
	}
	return filepath.Join(filepath.Dir(c.path), p)
}

// Target returns the cluster an order for cluster id should be delivered to.
func (c *Config) Target(cluster int32) int32 {
	if t, ok := c.ClusterAlias[cluster]; ok {
		return t
	}
	return cluster
}

func (c *Config) KnownCluster(cluster int32) bool {
	_, ok := c.Clusters[c.Target(cluster)]
	return ok
}

func (c *Config) ClusterName(cluster int32) string {
	if n, ok := c.Clusters[cluster]; ok {
		return n
	}
	return fmt.Sprintf("cluster %d", cluster)
}
