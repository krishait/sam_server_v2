// billingctl: command line client for the billing admin API.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"samsdk/internal/config"
)

const usage = `billingctl [-c billing.yaml] <command>

  status                         services, connected ctrl, order counts
  orders [status] [search]       last 100 orders (status: pending|sent|delivered|attention|cancelled|all)
  show <id|billno>               one order
  retry <id|billno>              send again now
  resync <id|billno>             ask the game for the account's sn again, then deliver
  cancel <id|billno> <reason>    never deliver this order
  delivered <id|billno> <reason> mark as delivered without sending
  grant <account> <role> <cluster> <goods> <reason>   grant a pack (as if paid)
  goods                          Charge.xml contents
  reload                         re-read Charge.xml
  backup                         copy the database to data/backups
  audit                          admin action log
`

var cfg *config.Config

func main() {
	cfgPath := flag.String("c", "billing.yaml", "config file")
	flag.Usage = func() { fmt.Fprint(os.Stderr, usage) }
	flag.Parse()
	args := flag.Args()
	if len(args) == 0 {
		flag.Usage()
		os.Exit(2)
	}
	var err error
	if cfg, err = config.Load(*cfgPath); err != nil {
		die(err)
	}
	switch args[0] {
	case "status":
		var s struct {
			Started  int64 `json:"started"`
			Clusters []struct {
				ID        int32  `json:"id"`
				Name      string `json:"name"`
				Connected bool   `json:"connected"`
				Peer      string `json:"peer"`
			} `json:"clusters"`
			Counts struct {
				ByStatus      map[string]int `json:"by_status"`
				OldestPending int64          `json:"oldest_pending"`
			} `json:"counts"`
			Version string `json:"version"`
		}
		call("GET", "/api/status", nil, &s)
		fmt.Printf("billing %s, running since %s\n", s.Version, ts(s.Started))
		for _, c := range s.Clusters {
			state := "NOT CONNECTED"
			if c.Connected {
				state = "connected " + c.Peer
			}
			fmt.Printf("  cluster %d %-20s %s\n", c.ID, c.Name, state)
		}
		fmt.Printf("orders: %v\n", s.Counts.ByStatus)
		if s.Counts.OldestPending > 0 {
			fmt.Printf("oldest undelivered: %s\n", ts(s.Counts.OldestPending))
		}
	case "orders":
		q := url.Values{}
		for _, a := range args[1:] {
			switch a {
			case "pending", "sent", "delivered", "attention", "cancelled":
				q.Set("status", a)
			case "all":
			default:
				q.Set("q", a)
			}
		}
		var r struct {
			Orders []map[string]any `json:"orders"`
			Total  int              `json:"total"`
		}
		call("GET", "/api/orders?"+q.Encode(), nil, &r)
		tw := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
		fmt.Fprintln(tw, "ID\tCREATED\tBILLNO\tACCOUNT\tROLE\tCL\tGOODS\tSTATUS\tSN\tTRIES\tMESSAGE")
		for _, o := range r.Orders {
			fmt.Fprintf(tw, "%v\t%s\t%v\t%v\t%v\t%v\t%v\t%v\t%v\t%v\t%v\n", num(o["id"]), ts(int64(o["created_at"].(float64))), o["order_id"],
				o["account"], num(o["role_id"]), num(o["target_cluster"]), o["goods_id"], o["status"], num(o["sn"]), num(o["attempts"]), o["last_error"])
		}
		tw.Flush()
		fmt.Printf("%d of %d\n", len(r.Orders), r.Total)
	case "show":
		need(args, 2)
		var r any
		call("GET", "/api/orders/"+url.PathEscape(args[1]), nil, &r)
		pretty(r)
	case "retry", "resync":
		need(args, 2)
		call("POST", "/api/orders/"+url.PathEscape(args[1])+"/"+args[0], map[string]string{}, nil)
		fmt.Println("ok")
	case "cancel", "delivered":
		need(args, 3)
		action := args[0]
		if action == "delivered" {
			action = "mark-delivered"
		}
		call("POST", "/api/orders/"+url.PathEscape(args[1])+"/"+action, map[string]string{"reason": strings.Join(args[2:], " ")}, nil)
		fmt.Println("ok")
	case "grant":
		need(args, 6)
		role, err1 := strconv.ParseInt(args[2], 10, 64)
		cl, err2 := strconv.ParseInt(args[3], 10, 32)
		if err1 != nil || err2 != nil {
			die(fmt.Errorf("role and cluster must be numbers"))
		}
		var r struct {
			Order map[string]any `json:"order"`
		}
		call("POST", "/api/grant", map[string]any{"account": args[1], "role_id": role, "cluster": cl, "goods_id": args[4],
			"note": strings.Join(args[5:], " ")}, &r)
		fmt.Println("order created:", r.Order["order_id"])
	case "goods":
		var r struct {
			Goods []map[string]any `json:"goods"`
		}
		call("GET", "/api/goods", nil, &r)
		tw := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
		fmt.Fprintln(tw, "ID\tPRICE\tCASH\tTYPE\tSUB\tLEAF\tNAME")
		for _, g := range r.Goods {
			fmt.Fprintf(tw, "%v\t%v\t%v\t%v\t%v\t%v\t%v\n", g["id"], g["price"], num(g["cash"]), num(g["type"]), num(g["sub_type"]), num(g["leaf_type"]), g["name"])
		}
		tw.Flush()
	case "reload", "backup":
		var r any
		call("POST", "/api/"+args[0], map[string]string{}, &r)
		pretty(r)
	case "audit":
		var r struct {
			Audit []struct {
				At      int64  `json:"at"`
				Actor   string `json:"actor"`
				Action  string `json:"action"`
				Details string `json:"details"`
			} `json:"audit"`
		}
		call("GET", "/api/audit", nil, &r)
		for _, a := range r.Audit {
			fmt.Printf("%s  %-24s %-16s %s\n", ts(a.At), a.Actor, a.Action, a.Details)
		}
	default:
		flag.Usage()
		os.Exit(2)
	}
}

func need(args []string, n int) {
	if len(args) < n {
		flag.Usage()
		os.Exit(2)
	}
}

func num(v any) string {
	if f, ok := v.(float64); ok {
		return strconv.FormatInt(int64(f), 10)
	}
	return fmt.Sprint(v)
}

func ts(t int64) string {
	if t == 0 {
		return "-"
	}
	return time.Unix(t, 0).Format("2006-01-02 15:04:05")
}

func pretty(v any) {
	b, _ := json.MarshalIndent(v, "", "  ")
	fmt.Println(string(b))
}

func die(err error) {
	fmt.Fprintln(os.Stderr, "error:", err)
	os.Exit(1)
}

func call(method, path string, body any, out any) {
	addr := cfg.Admin.Listen
	if strings.HasPrefix(addr, "0.0.0.0:") || strings.HasPrefix(addr, ":") {
		addr = "127.0.0.1:" + addr[strings.LastIndex(addr, ":")+1:]
	}
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, "http://"+addr+path, rd)
	req.SetBasicAuth(cfg.Admin.User, cfg.Admin.Password)
	req.Header.Set("X-Requested-With", "billingctl")
	if u := os.Getenv("SUDO_USER"); u != "" {
		req.Header.Set("X-Actor", "cli:"+u)
	} else if u := os.Getenv("USER"); u != "" {
		req.Header.Set("X-Actor", "cli:"+u)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		die(fmt.Errorf("billing is not reachable at %s: %v", addr, err))
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		var e struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(data, &e) == nil && e.Error != "" {
			die(fmt.Errorf("%s", e.Error))
		}
		die(fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(data))))
	}
	if out != nil {
		if err := json.Unmarshal(data, out); err != nil {
			die(err)
		}
	}
}
