// logd: SAM log collector, compatible replacement of SDK/logd (port 11000).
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

	"samsdk/internal/logd"
	"samsdk/internal/logx"
)

var version = "dev"

func main() {
	cfgPath := flag.String("c", "logd.yaml", "config file")
	check := flag.Bool("check", false, "check the config and exit")
	flag.Parse()
	cfg, err := logd.Load(*cfgPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "config:", err)
		os.Exit(2)
	}
	if *check {
		fmt.Printf("config OK, logs go to %s\n", cfg.Rel(cfg.LogPath))
		return
	}
	if err := logx.Setup(cfg.Rel(cfg.Log.File), cfg.Log.MaxMB, cfg.Log.Keep, false, os.Getenv("LOGD_LOG_STDERR") == "1"); err != nil {
		fmt.Fprintln(os.Stderr, "log:", err)
		os.Exit(2)
	}
	logd.Version = version
	logx.Info("logd %s starting, logs go to %s", version, cfg.Rel(cfg.LogPath))
	spam := logd.NewSpamCounter()
	w := logd.NewWriter(cfg, spam)
	w.Maintain()
	srv := &logd.Server{W: w, MaxFrame: cfg.MaxFrameSize}
	if err := srv.Listen(cfg.Listen); err != nil {
		logx.Error("listen %s: %v", cfg.Listen, err)
		os.Exit(1)
	}
	var web *http.Server
	if cfg.Web.Listen != "" {
		web = (&logd.Web{Cfg: cfg, W: w, S: srv, Spam: spam, Started: time.Now()}).Server()
		go func() {
			logx.Info("web page on %s", cfg.Web.Listen)
			if err := web.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				logx.Error("web %s: %v", cfg.Web.Listen, err)
			}
		}()
	}
	go func() {
		flush := time.NewTicker(time.Second)
		maint := time.NewTicker(5 * time.Minute)
		for {
			select {
			case <-flush.C:
				w.Flush()
			case <-maint.C:
				w.Maintain()
			}
		}
	}()
	sig := make(chan os.Signal, 4)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGUSR1)
	for s := range sig {
		if s == syscall.SIGHUP || s == syscall.SIGUSR1 {
			w.Reopen()
			logx.Reopen()
			logx.Info("files reopened (%s)", s)
			continue
		}
		logx.Info("stopping (%s)", s)
		if web != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			_ = web.Shutdown(ctx)
			cancel()
		}
		srv.Close()
		w.Close()
		logx.Info("stopped")
		return
	}
}
