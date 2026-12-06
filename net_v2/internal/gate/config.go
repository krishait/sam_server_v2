package gate

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// InstanceConfig holds the configuration for one logical Gate instance
// ([GateServer<ID>], [LineServer<ID>], and [CtrlClient] from gamesys.conf).
type InstanceConfig struct {
	ID                int
	GateListen        string
	LineListen        string
	CtrlAddr          string
	MaxAccounts       int
	HalfLoginAccounts int
	ClientVersion     int
	Compress          bool
	TCPNoDelay        bool
}

// ParseGateIDs parses a comma-separated list of gate IDs (e.g. "1,2,3,4,5,6").
// When s is empty, it defaults to []int{1, 2, 3, 4, 5, 6}.
func ParseGateIDs(s string) ([]int, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return []int{1, 2, 3, 4, 5, 6}, nil
	}
	parts := strings.Split(s, ",")
	out := make([]int, 0, len(parts))
	seen := make(map[int]bool, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		v, err := strconv.Atoi(p)
		if err != nil || v <= 0 {
			return nil, fmt.Errorf("invalid gate id %q", p)
		}
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no gate ids specified")
	}
	return out, nil
}

// LoadConfig reads a legacy GNET gamesys.conf INI file and builds InstanceConfig
// values for each requested gate ID.
func LoadConfig(path string, ids []int) ([]InstanceConfig, error) {
	if len(ids) == 0 {
		ids = []int{1, 2, 3, 4, 5, 6}
	}
	sections, err := parseINI(path)
	if err != nil {
		return nil, err
	}

	ctrlSec := sections["CtrlClient"]
	ctrlHost := ctrlSec["address"]
	if ctrlHost == "" {
		ctrlHost = "127.0.0.1"
	}
	ctrlPort := ctrlSec["port"]
	if ctrlPort == "" {
		ctrlPort = "31100"
	}
	ctrlAddr := ctrlHost + ":" + ctrlPort

	out := make([]InstanceConfig, 0, len(ids))
	for _, id := range ids {
		gSecName := fmt.Sprintf("GateServer%d", id)
		lSecName := fmt.Sprintf("LineServer%d", id)
		gSec, ok := sections[gSecName]
		if !ok {
			return nil, fmt.Errorf("missing section [%s] in %s", gSecName, path)
		}
		lSec, ok := sections[lSecName]
		if !ok {
			return nil, fmt.Errorf("missing section [%s] in %s", lSecName, path)
		}

		gAddr := gSec["address"]
		if gAddr == "" {
			gAddr = "0.0.0.0"
		}
		gPort := gSec["port"]
		if gPort == "" {
			return nil, fmt.Errorf("[%s] missing port", gSecName)
		}

		lAddr := lSec["address"]
		if lAddr == "" {
			lAddr = "0.0.0.0"
		}
		lPort := lSec["port"]
		if lPort == "" {
			return nil, fmt.Errorf("[%s] missing port", lSecName)
		}

		maxAcc := parseIntDefault(gSec["max_accounts"], 3000)
		halfAcc := parseIntDefault(gSec["halflogin_accounts"], 6000)
		cliVer := parseIntDefault(gSec["client_version"], 210)
		compress := parseIntDefault(gSec["compress"], 0) != 0
		noDelay := parseIntDefault(gSec["tcp_nodelay"], 0) != 0

		out = append(out, InstanceConfig{
			ID:                id,
			GateListen:        gAddr + ":" + gPort,
			LineListen:        lAddr + ":" + lPort,
			CtrlAddr:          ctrlAddr,
			MaxAccounts:       maxAcc,
			HalfLoginAccounts: halfAcc,
			ClientVersion:     cliVer,
			Compress:          compress,
			TCPNoDelay:        noDelay,
		})
	}
	return out, nil
}

func parseIntDefault(s string, def int) int {
	s = strings.TrimSpace(s)
	if s == "" {
		return def
	}
	v, err := strconv.Atoi(s)
	if err != nil {
		return def
	}
	return v
}

func parseINI(path string) (map[string]map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	res := make(map[string]map[string]string)
	cur := ""
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, ";") || strings.HasPrefix(line, "#") {
			continue
		}
		if idx := strings.IndexAny(line, ";#"); idx >= 0 {
			line = strings.TrimSpace(line[:idx])
		}
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			cur = strings.TrimSpace(line[1 : len(line)-1])
			if _, ok := res[cur]; !ok {
				res[cur] = make(map[string]string)
			}
			continue
		}
		eq := strings.IndexByte(line, '=')
		if eq <= 0 || cur == "" {
			continue
		}
		k := strings.TrimSpace(line[:eq])
		v := strings.TrimSpace(line[eq+1:])
		res[cur][k] = v
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return res, nil
}
