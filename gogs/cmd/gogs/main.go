// Command gogs runs the Go gs line skeleton (net_v2 section 4).
//
//	gogs -config gogs.yaml
//
// gogs.yaml (see docs/GOGS.md):
//
//	line_id: 6
//	line_name: Go6
//	player_limit: 50
//	ctrl_addr: 127.0.0.1:<ctrl line_listen port>
//	db_addr: 127.0.0.1:<db port>
//	gates:
//	  - {id: 1, addr: 127.0.0.1:<gate line_listen port>}
//	data_data_version: 229089     # same as the C++ gs lines, or gate refuses
//	data_struct_version: 1
//	task_data_version: 231332
//	task_struct_version: 101
//	default_world: 1
//	view_radius: 60
//	save_roles: false             # true = PutRole at logout (position)
//	register_worlds: false        # true = ctrl may route world changes here
package main

import (
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"gopkg.in/yaml.v3"

	"samnet/gogs/internal/gogs"
)

func main() {
	cfgPath := flag.String("config", "gogs.yaml", "config file")
	status := flag.Duration("status", time.Minute, "status log interval (0 = off)")
	flag.Parse()

	cfg := gogs.DefaultConfig()
	b, err := os.ReadFile(*cfgPath)
	if err != nil {
		log.Fatalf("gogs: %v", err)
	}
	if err := yaml.Unmarshal(b, &cfg); err != nil {
		log.Fatalf("gogs: %s: %v", *cfgPath, err)
	}
	if cfg.CtrlAddr == "" || len(cfg.Gates) == 0 {
		log.Fatalf("gogs: ctrl_addr and gates are required")
	}
	srv := gogs.New(cfg)
	srv.Start()
	log.Printf("gogs: line %d (%s) started", cfg.LineID, cfg.LineName)

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	var tick <-chan time.Time
	if *status > 0 {
		t := time.NewTicker(*status)
		defer t.Stop()
		tick = t.C
	}
	for {
		select {
		case <-sig:
			srv.Close()
			return
		case <-tick:
			for _, l := range srv.StatusLines() {
				log.Print(l)
			}
		}
	}
}
