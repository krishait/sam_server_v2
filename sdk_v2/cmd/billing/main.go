// billing: SAM payment delivery service, wire-compatible replacement of SDK/billing.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"samsdk/internal/admin"
	"samsdk/internal/config"
	"samsdk/internal/core"
	"samsdk/internal/funcswitch"
	"samsdk/internal/gnetsrv"
	"samsdk/internal/goods"
	"samsdk/internal/logx"
	"samsdk/internal/notify"
	"samsdk/internal/store"
)

var version = "dev"

func main() {
	cfgPath := flag.String("c", "billing.yaml", "config file")
	check := flag.Bool("check", false, "check the config and Charge.xml, then exit")
	showVer := flag.Bool("version", false, "print version")
	flag.Parse()
	if *showVer {
		fmt.Println(version)
		return
	}
	cfg, err := config.Load(*cfgPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "config:", err)
		os.Exit(2)
	}
	cat := goods.NewCatalog(cfg.Rel(cfg.ChargeXML))
	n, warns, err := cat.Reload()
	if err != nil {
		fmt.Fprintln(os.Stderr, "Charge.xml:", err)
		os.Exit(2)
	}
	if *check {
		fmt.Printf("config OK, %d goods in Charge.xml\n", n)
		for _, w := range warns {
			fmt.Println("warning:", w)
		}
		if cfg.SendFuncSwitch {
			fs, err := funcswitch.LoadFile(cfg.Rel(cfg.FuncSwitchXML))
			if err != nil {
				fmt.Fprintln(os.Stderr, "funcswitch.xml:", err)
				os.Exit(2)
			}
			fmt.Printf("funcswitch.xml OK, %d groups, %d functions\n", len(fs.Groups), len(fs.Names))
		}
		return
	}
	echo := os.Getenv("BILLING_LOG_STDERR") == "1"
	if err := logx.Setup(cfg.Rel(cfg.Log.File), cfg.Log.MaxMB, cfg.Log.Keep, cfg.Log.Debug, echo); err != nil {
		fmt.Fprintln(os.Stderr, "log:", err)
		os.Exit(2)
	}
	admin.Version = version
	logx.Info("billing %s starting, config %s, %d goods", version, *cfgPath, n)
	for _, w := range warns {
		logx.Warn("Charge.xml: %s", w)
	}
	if len(cfg.Notify.AllowIPs) == 0 && cfg.Notify.HMACSecret == "" {
		logx.Warn("notify: no allow_ips and no hmac_secret: ANYONE who reaches %s can create orders", cfg.Notify.Listen)
	}

	st, err := store.Open(cfg.Rel(cfg.DB))
	if err != nil {
		logx.Error("db: %v", err)
		os.Exit(1)
	}
	b := core.New(cfg, st, cat)
	b.ReloadFuncSwitch() // load funcswitch.xml now so a bad file shows in the log at start

	gs := &gnetsrv.Server{B: b, MaxFrame: cfg.GNet.MaxFrameSize}
	if err := gs.Listen(cfg.GNet.Listen); err != nil {
		logx.Error("gnet listen %s: %v", cfg.GNet.Listen, err)
		os.Exit(1)
	}
	nh, err := notify.New(b, cfg)
	if err != nil {
		logx.Error("%v", err)
		os.Exit(1)
	}
	ns := nh.Server()
	as := (&admin.API{B: b, Cfg: cfg}).Server()
	for _, srv := range []*http.Server{ns, as} {
		srv := srv
		go func() {
			logx.Info("HTTP listening on %s", srv.Addr)
			if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				logx.Error("http %s: %v", srv.Addr, err)
				os.Exit(1)
			}
		}()
	}
	go b.Run()
	go dailyBackup(st, cfg)

	sig := make(chan os.Signal, 4)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGUSR1, syscall.SIGUSR2)
	for s := range sig {
		switch s {
		case syscall.SIGHUP, syscall.SIGUSR1: // SIGUSR1 = servman.sh option 6 (reload), as with the old billing
			if n, w, err := cat.Reload(); err != nil {
				logx.Error("Charge.xml reload refused, previous list kept: %v", err)
			} else {
				logx.Info("Charge.xml reloaded (%s): %d goods %v", s, n, w)
				st.Audit("signal", "reload", fmt.Sprintf("Charge.xml: %d goods", n))
			}
			b.ReloadFuncSwitch() // funcswitch.xml too, sent to every ctrl when it changed
		case syscall.SIGUSR2:
			logx.Reopen()
		default:
			logx.Info("stopping (%s)", s)
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			_ = ns.Shutdown(ctx)
			_ = as.Shutdown(ctx)
			cancel()
			b.Stop()
			gs.Close()
			st.Close()
			logx.Info("stopped")
			return
		}
	}
}

// dailyBackup copies the database once a day (and once at start) to data/backups, keeping 30 copies.
func dailyBackup(st *store.Store, cfg *config.Config) {
	for {
		if p, err := admin.MakeBackup(st, cfg, 30); err != nil {
			logx.Error("daily backup: %v", err)
		} else {
			logx.Info("backup written: %s", p)
		}
		time.Sleep(24 * time.Hour)
	}
}
