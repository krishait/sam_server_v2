package main

import (
	"context"
	"errors"
	"flag"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"samnet/internal/admin"
	"samnet/internal/config"
	"samnet/internal/ctrl"
	"samnet/internal/gate"
	"samnet/internal/gnetsrv"
	"samnet/internal/gslog"
	"samnet/internal/handler"
	"samnet/internal/migrate"
	"samnet/internal/query"
	"samnet/internal/store"
)

func main() {
	enableDB := flag.Bool("enable-db", true, "enable GNET db service")
	dbConf := flag.String("db-conf", "", "legacy db gamesys.conf INI path")
	yamlPath := flag.String("c", "", "YAML config path")
	dbPath := flag.String("db-path", "", "override SQLite DB path")
	dbListen := flag.String("db-listen", "", "override db TCP listen address")

	enableQuery := flag.Bool("enable-query", true, "enable GNET query (auction search) service")
	queryConf := flag.String("query-conf", "", "legacy query gamesys.conf INI path")
	queryListen := flag.String("query-listen", "", "override query TCP listen address")
	queryNameFile := flag.String("query-name-file", "", "path to data_name_essence.bytes")
	queryDataFile := flag.String("query-data-file", "", "optional path to data_base.bytes")

	enableGate := flag.Bool("enable-gate", false, "enable GNET gate services")
	gateConf := flag.String("gate-conf", "", "legacy gate gamesys.conf INI path")
	gateIDs := flag.String("gate-ids", "1,2,3,4,5,6", "comma-separated gate server IDs to run")

	enableCtrl := flag.Bool("enable-ctrl", false, "enable GNET ctrl service")
	ctrlConf := flag.String("ctrl-conf", "", "legacy ctrl gamesys.conf INI path")
	ctrlExtConf := flag.String("ctrlext-conf", "", "ctrlext.conf auth policy path")

	adminAddr := flag.String("admin", "", "override HTTP admin listen address")
	adminPass := flag.String("admin-pass", "", "optional admin UI password")
	dataDir := flag.String("data-dir", "", "directory scanned for server DBs in transfer/merge UI")
	defaultRolesSeed := flag.String("default-roles-seed", "", "path to starter role templates seed file (SQL or JSON)")
	logPath := flag.String("log", "", "override log file path")
	gslogPath := flag.String("gslog", "", "enable the gs command journal at this SQLite path (gslog: section in YAML)")
	flag.Parse()

	visited := make(map[string]bool)
	flag.Visit(func(f *flag.Flag) { visited[f.Name] = true })

	cfg := config.Default()
	var err error
	if *dbConf != "" {
		cfg, err = config.LoadINI(*dbConf)
		if err != nil {
			log.Fatalf("load db ini config %q: %v", *dbConf, err)
		}
	}
	if *yamlPath != "" {
		cfg, err = config.LoadYAML(*yamlPath)
		if err != nil {
			log.Fatalf("load yaml config %q: %v", *yamlPath, err)
		}
	}
	if visited["db-path"] {
		cfg.DBPath = *dbPath
	}
	if visited["db-listen"] {
		cfg.Listen = *dbListen
	}
	if visited["admin"] {
		cfg.AdminListen = *adminAddr
	}
	if visited["admin-pass"] {
		cfg.AdminPass = *adminPass
	}
	if visited["data-dir"] {
		cfg.DataDir = *dataDir
	}
	if visited["default-roles-seed"] {
		cfg.DefaultRolesSeed = *defaultRolesSeed
	}
	if visited["log"] {
		cfg.LogFile = *logPath
	}

	if *queryConf != "" {
		qc, qerr := query.LoadQueryINI(*queryConf)
		if qerr != nil {
			log.Fatalf("load query ini config %q: %v", *queryConf, qerr)
		}
		cfg.QueryListen = qc.Listen
		cfg.QueryNameFile = qc.NameFile
		cfg.QueryDataFile = qc.DataFile
		cfg.QueryPageSize = qc.PageSize
	}
	if visited["query-listen"] {
		cfg.QueryListen = *queryListen
	}
	if visited["query-name-file"] {
		cfg.QueryNameFile = *queryNameFile
	}
	if visited["query-data-file"] {
		cfg.QueryDataFile = *queryDataFile
	}
	if visited["gate-conf"] {
		cfg.GateConf = *gateConf
	}
	if visited["ctrl-conf"] {
		cfg.CtrlConf = *ctrlConf
	}
	if visited["ctrlext-conf"] {
		cfg.CtrlExtConf = *ctrlExtConf
	}
	if visited["gate-ids"] || len(cfg.GateIDs) == 0 {
		parsedIDs, perr := gate.ParseGateIDs(*gateIDs)
		if perr != nil {
			log.Fatalf("parse -gate-ids %q: %v", *gateIDs, perr)
		}
		cfg.GateIDs = parsedIDs
	}

	log.SetFlags(log.LstdFlags | log.Lmicroseconds)
	if cfg.LogFile != "" {
		if err := os.MkdirAll(filepath.Dir(cfg.LogFile), 0o755); err != nil {
			log.Fatalf("mkdir log dir: %v", err)
		}
		lf, err := os.OpenFile(cfg.LogFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if err != nil {
			log.Fatalf("open log file %q: %v", cfg.LogFile, err)
		}
		defer lf.Close()
		log.SetOutput(io.MultiWriter(os.Stderr, lf))
	}

	var st *store.Store
	var dbSrv *gnetsrv.Server
	if *enableDB {
		if cfg.DBPath == "" {
			log.Fatal("db_path must not be empty when -enable-db=true")
		}
		if err := os.MkdirAll(filepath.Dir(cfg.DBPath), 0o755); err != nil {
			log.Fatalf("mkdir db dir: %v", err)
		}
		st, err = store.Open(cfg.DBPath)
		if err != nil {
			log.Fatalf("open sqlite %q: %v", cfg.DBPath, err)
		}
		counts, err := st.TableCounts()
		if err != nil {
			log.Fatalf("table counts: %v", err)
		}
		totalRows := 0
		for _, c := range counts {
			totalRows += c
		}
		if counts["base"] > 1 {
			var idxCnt int
			_ = st.ReadTx(func(tx *store.Tx) error {
				return tx.DBTx().QueryRow(`SELECT COUNT(*) FROM idx_roles`).Scan(&idxCnt)
			})
			if idxCnt == 0 {
				if stIdx, err := migrate.RebuildIndexes(st); err == nil {
					log.Printf("rebuilt SQLite search indexes: accounts=%d roles=%d leagues=%d", stIdx.Accounts, stIdx.Roles, stIdx.Leagues)
				}
			}
		}

		if cfg.DefaultRolesSeed == "" && cfg.QueryDataFile != "" {
			cfg.DefaultRolesSeed = filepath.Join(filepath.Dir(cfg.QueryDataFile), "default_roles_seed.sql")
		}
		if seeded, serr := migrate.AutoSeedRoleTemplates(st, cfg.DefaultRolesSeed); serr != nil {
			log.Printf("WARNING auto-seed starter role templates from %q: %v", cfg.DefaultRolesSeed, serr)
		} else if seeded > 0 {
			log.Printf("samnet[db] auto-seeded %d starter role templates from %s", seeded, cfg.DefaultRolesSeed)
		}

		h := handler.New(cfg, st)
		dbSrv = &gnetsrv.Server{
			Disp:     h,
			MaxFrame: cfg.MaxFrameBytes,
		}
		if err := dbSrv.Listen(cfg.Listen); err != nil {
			_ = st.Close()
			log.Fatalf("db listen %s: %v", cfg.Listen, err)
		}
		log.Printf("samnet[db] ready: listen=%s db=%s local_id=%d cluster_id=%d game_id=%d rows=%d",
			cfg.Listen, cfg.DBPath, cfg.LocalID, cfg.ClusterID, cfg.GameID, totalRows)
	}

	var qEng *query.Engine
	var qSrv *gnetsrv.Server
	if *enableQuery {
		qEng = query.NewEngine(cfg.QueryPageSize)
		if cfg.QueryNameFile != "" {
			names, nerr := query.LoadNameEssence(cfg.QueryNameFile)
			if nerr != nil {
				log.Printf("WARNING load query name_file %q: %v", cfg.QueryNameFile, nerr)
			} else {
				qEng.SetItemNames(names)
				log.Printf("samnet[query] loaded %d item names from %s", len(names), cfg.QueryNameFile)
			}
		}
		if cfg.QueryDataFile != "" { // item use level / quality / class for auction filters
			meta, merr := query.LoadItemMeta(cfg.QueryDataFile)
			if merr != nil {
				log.Printf("WARNING load query data_file %q: %v", cfg.QueryDataFile, merr)
			} else {
				qEng.SetItemMeta(meta)
				log.Printf("samnet[query] loaded %d item meta from %s", len(meta), cfg.QueryDataFile)
			}
		}
		qHandler := query.NewHandler(qEng)
		qSrv = &gnetsrv.Server{
			Disp:     qHandler,
			MaxFrame: cfg.MaxFrameBytes,
		}
		if err := qSrv.Listen(cfg.QueryListen); err != nil {
			if dbSrv != nil {
				dbSrv.Close()
			}
			if st != nil {
				_ = st.Close()
			}
			log.Fatalf("query listen %s: %v", cfg.QueryListen, err)
		}
		log.Printf("samnet[query] ready: listen=%s page_size=%d", cfg.QueryListen, cfg.QueryPageSize)
	}

	var ctrlSrv *ctrl.Server
	if *enableCtrl || cfg.CtrlConf != "" {
		cCfg, cerr := ctrl.LoadConfig(cfg.CtrlConf)
		if cerr != nil {
			if qSrv != nil {
				qSrv.Close()
			}
			if dbSrv != nil {
				dbSrv.Close()
			}
			if st != nil {
				_ = st.Close()
			}
			log.Fatalf("load ctrl config %q: %v", cfg.CtrlConf, cerr)
		}
		authChk, aerr := ctrl.LoadCtrlExt(cfg.CtrlExtConf)
		if aerr != nil {
			if qSrv != nil {
				qSrv.Close()
			}
			if dbSrv != nil {
				dbSrv.Close()
			}
			if st != nil {
				_ = st.Close()
			}
			log.Fatalf("load ctrlext config %q: %v", cfg.CtrlExtConf, aerr)
		}
		ctrlSrv = ctrl.NewServer(cCfg, authChk)
		if serr := ctrlSrv.Start(); serr != nil {
			if qSrv != nil {
				qSrv.Close()
			}
			if dbSrv != nil {
				dbSrv.Close()
			}
			if st != nil {
				_ = st.Close()
			}
			log.Fatalf("start ctrl service: %v", serr)
		}
		log.Printf("samnet[ctrl] ready: cluster=%d game_id=%d centralcs=%v central_listen=%s central_addr=%s gates=%s lines=%s db=%s",
			cCfg.ClusterID, cCfg.GameID, cCfg.CentralCS, cCfg.CentralCtrlListen, cCfg.CentralCtrlAddr, cCfg.CtrlListen, cCfg.LineListen, cCfg.DBAddr)
	}

	var gateMgr *gate.Manager
	if *enableGate || cfg.GateConf != "" {
		if cfg.GateConf == "" {
			log.Fatalf("gate enabled but -gate-conf / gate_conf is empty")
		}
		gateCfgs, gerr := gate.LoadConfig(cfg.GateConf, cfg.GateIDs)
		if gerr != nil {
			if ctrlSrv != nil {
				ctrlSrv.Close()
			}
			if qSrv != nil {
				qSrv.Close()
			}
			if dbSrv != nil {
				dbSrv.Close()
			}
			if st != nil {
				_ = st.Close()
			}
			log.Fatalf("load gate config %q: %v", cfg.GateConf, gerr)
		}
		gateMgr, gerr = gate.NewManager(gateCfgs)
		if gerr != nil {
			if ctrlSrv != nil {
				ctrlSrv.Close()
			}
			if qSrv != nil {
				qSrv.Close()
			}
			if dbSrv != nil {
				dbSrv.Close()
			}
			if st != nil {
				_ = st.Close()
			}
			log.Fatalf("start gate manager: %v", gerr)
		}
		log.Printf("samnet[gate] ready: instances=%d ids=%v", len(gateCfgs), cfg.GateIDs)
	}

	var gsRec *gslog.Recorder
	if *gslogPath != "" {
		cfg.GSLog.Enabled = true
		cfg.GSLog.Path = *gslogPath
	}
	if gateMgr != nil && cfg.GSLog.Enabled {
		rec, rerr := gslog.Open(cfg.GSLog)
		if rerr != nil {
			log.Printf("samnet[gslog] disabled: %v", rerr)
		} else {
			gsRec = rec
			gateMgr.SetRecorder(rec)
			log.Printf("samnet[gslog] recording gs commands to %s (keep %d days, s2c=%v)", rec.Stats()["path"], rec.Stats()["keep_days"], cfg.GSLog.S2C)
		}
	}

	var adm *admin.Admin
	if cfg.AdminListen != "" || (ctrlSrv != nil && st != nil) {
		adm = admin.New(cfg, st, dbSrv)
	}

	// IWEB (site <-> game admin port, [IWEBManager] in ctrl gamesys.conf).
	var iweb *admin.IWEB
	if ctrlSrv != nil {
		if st == nil {
			if l, _, _, _, _ := ctrlSrv.IWEBSettings(); l != "" {
				log.Printf("samnet[iweb] disabled: needs the db service in the same process (-enable-db)")
			}
		} else {
			var ierr error
			iweb, ierr = adm.StartIWEB(ctrlSrv)
			if ierr != nil {
				log.Printf("samnet[iweb] not started: %v", ierr)
			}
		}
	}

	var httpSrv *http.Server
	if cfg.AdminListen != "" {
		if qSrv != nil && qEng != nil {
			adm.SetExtraStats("query", func() map[string]any {
				s := qSrv.Stats()
				for k, v := range qEng.Stats() {
					s[k] = v
				}
				return s
			})
		}
		if ctrlSrv != nil {
			adm.SetExtraStats("ctrl", ctrlSrv.Stats)
			adm.SetLive(ctrlSrv)
		}
		if gateMgr != nil {
			adm.SetExtraStats("gate", gateMgr.Stats)
			adm.SetGate(gateMgr)
		}
		adm.StartBackupSchedule()
		adm.StartTelemetry(10 * time.Second)
		if gsRec != nil {
			adm.SetGSLog(gsRec)
		}
		httpSrv = &http.Server{
			Addr:              cfg.AdminListen,
			Handler:           adm.Handler(),
			ReadHeaderTimeout: 5 * time.Second,
		}
		go func() {
			log.Printf("samnet[admin] Web UI listening on http://%s", cfg.AdminListen)
			if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				log.Printf("admin http error: %v", err)
			}
		}()
	}

	sigCh := make(chan os.Signal, 2)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	sig := <-sigCh
	log.Printf("received signal %s, shutting down samnet...", sig)

	if iweb != nil {
		iweb.Close()
	}
	if gateMgr != nil {
		gateMgr.Close()
	}
	if gsRec != nil {
		gsRec.Close()
	}
	if ctrlSrv != nil {
		ctrlSrv.Close()
	}
	if qSrv != nil {
		qSrv.Close()
	}
	if dbSrv != nil {
		dbSrv.Close()
	}
	if adm != nil {
		adm.StopTelemetry()
	}
	if httpSrv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_ = httpSrv.Shutdown(ctx)
		cancel()
	}
	if st != nil {
		if _, err := st.DB().Exec("PRAGMA wal_checkpoint(TRUNCATE)"); err != nil {
			log.Printf("wal_checkpoint error: %v", err)
		}
		if err := st.Close(); err != nil {
			log.Printf("store close error: %v", err)
		}
	}
	log.Printf("samnet shutdown complete")
}
