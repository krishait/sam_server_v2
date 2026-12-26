#!/usr/bin/env bash
set -u

BASE_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
RUN_DIR="$BASE_DIR/run"
BIN_DIR="$BASE_DIR/bin"

GREEN='\e[32m'
RED='\e[31m'
BLUE='\e[34m'
YELLOW='\e[33m'
NC='\e[0m'

log_info() { echo -e "${BLUE}$*${NC}"; }
log_ok()   { echo -e "${GREEN}$*${NC}"; }
log_warn() { echo -e "${YELLOW}$*${NC}"; }
log_err()  { echo -e "${RED}$*${NC}"; }

pid_alive() {
    local pf="$1"
    [ -f "$pf" ] || return 1
    local pid
    pid="$(tr -d '[:space:]' < "$pf" 2>/dev/null || true)"
    [ -n "$pid" ] || return 1
    kill -0 "$pid" 2>/dev/null
}

read_pid() {
    local pf="$1"
    if pid_alive "$pf"; then
        tr -d '[:space:]' < "$pf"
    fi
}

port_open() {
    local port="$1"
    if command -v ss >/dev/null 2>&1; then
        ss -ntl 2>/dev/null | grep -qE "[:.]${port}[[:space:]]"
    elif command -v netstat >/dev/null 2>&1; then
        netstat -ntl 2>/dev/null | grep -q ":${port} "
    else
        return 1
    fi
}

start_daemon() {
    local name="$1" workdir="$2" logfile="$3" pidfile="$4"
    shift 4
    if pid_alive "$pidfile"; then
        log_warn "$name already running (pid $(read_pid "$pidfile"))"
        return 0
    fi
    mkdir -p "$RUN_DIR" "$(dirname "$logfile")"
    (
        cd "$workdir" || exit 1
        setsid nohup "$@" >> "$logfile" 2>&1 < /dev/null &
        echo $! > "$pidfile"
    )
    sleep 1
    if pid_alive "$pidfile"; then
        log_ok "$name started (pid $(read_pid "$pidfile"))"
        return 0
    fi
    rm -f "$pidfile"
    log_err "$name failed to start; see $logfile"
    tail -n 20 "$logfile" 2>/dev/null || true
    return 1
}

stop_daemon() {
    local name="$1" pidfile="$2"
    if ! pid_alive "$pidfile"; then
        rm -f "$pidfile"
        log_warn "$name is not running"
        return 0
    fi
    local pid
    pid="$(read_pid "$pidfile")"
    log_err "Stopping $name (pid $pid)..."
    kill -TERM "$pid" 2>/dev/null || true
    local i
    for i in $(seq 1 10); do
        sleep 1
        if ! kill -0 "$pid" 2>/dev/null; then
            rm -f "$pidfile"
            log_ok "$name stopped"
            return 0
        fi
    done
    kill -KILL "$pid" 2>/dev/null || true
    rm -f "$pidfile"
    log_warn "$name killed"
}

ensure_link() {
    local source="$1" dest="$2"
    mkdir -p "$(dirname "$dest")"
    if [ -L "$dest" ]; then
        if [ "$(readlink "$dest")" = "$source" ]; then
            return 0
        fi
        ln -sfn "$source" "$dest"
        log_warn "Updated link: $dest -> $source"
    elif [ -e "$dest" ]; then
        rm -rf "$dest"
        ln -s "$source" "$dest"
        log_warn "Replaced with link: $dest -> $source"
    else
        ln -s "$source" "$dest"
        log_ok "Created link: $dest -> $source"
    fi
}

setup_release() {
    log_info "=== Preparing gogs_server release in $BASE_DIR ==="
    mkdir -p "$RUN_DIR" \
        "$BASE_DIR/SDK/billing/logs" "$BASE_DIR/SDK/billing/data" \
        "$BASE_DIR/SDK/logd/logs" "$BASE_DIR/SDK/logd/export_logs" \
        "$BASE_DIR/SDK/hestia/logs" "$BASE_DIR/SDK/hestia/events" \
        "$BASE_DIR/cross/net/data" "$BASE_DIR/cross/net/logs" "$BASE_DIR/cross/game/logs" \
        "$BASE_DIR/server1/net/data" "$BASE_DIR/server1/net/logs" "$BASE_DIR/server1/game/logs"

    chmod +x "$BASE_DIR/servman.sh" 2>/dev/null || true
    for b in samnet wdb2sqlite dbproxy gsbot gogs skillhost growthhost e2etest; do
        [ -f "$BIN_DIR/$b" ] && chmod +x "$BIN_DIR/$b"
    done
    for b in SDK/billing/billing SDK/billing/billingctl SDK/logd/logd SDK/hestia/hestia; do
        [ -f "$BASE_DIR/$b" ] && chmod +x "$BASE_DIR/$b"
    done
    for b in config/topscript config/toplist; do
        [ -f "$BASE_DIR/$b" ] && chmod +x "$BASE_DIR/$b"
    done

    if [ ! -f "$BIN_DIR/gs" ]; then
        if [ -f "$BIN_DIR/gs.gz" ]; then
            log_info "Unpacking bin/gs.gz -> bin/gs..."
            gzip -dk "$BIN_DIR/gs.gz"
            chmod +x "$BIN_DIR/gs"
            log_ok "Unpacked bin/gs"
        else
            log_warn "bin/gs.gz not found; skillhost/C++ gs will be unavailable"
        fi
    else
        chmod +x "$BIN_DIR/gs"
    fi

    local srv
    for srv in cross server1; do
        ensure_link "../config" "$BASE_DIR/$srv/config"
        ensure_link "../../config" "$BASE_DIR/$srv/game/config"
        ensure_link "../../bin/gs" "$BASE_DIR/$srv/game/gs"
        ensure_link "../../bin/libskill.so" "$BASE_DIR/$srv/game/libskill.so"
        ensure_link "../../bin/libtask.so" "$BASE_DIR/$srv/game/libtask.so"
        ensure_link "../../../config/data_base.bytes" "$BASE_DIR/$srv/net/ctrl/data_base.bytes"
        ensure_link "../../../config/tasks.bytes" "$BASE_DIR/$srv/net/ctrl/tasks.bytes"
        ensure_link "../../../config/tab/home_world.txt" "$BASE_DIR/$srv/net/ctrl/home_world.txt"
        ensure_link "../../../config/data_base.bytes" "$BASE_DIR/$srv/net/query/data_base.bytes"
        ensure_link "../../../config/data_name_essence.bytes" "$BASE_DIR/$srv/net/query/data_name_essence.bytes"
    done

    local copied_example=0
    if [ ! -f "$BASE_DIR/SDK/billing/billing.yaml" ] && [ -f "$BASE_DIR/SDK/billing/billing.yaml.example" ]; then
        cp "$BASE_DIR/SDK/billing/billing.yaml.example" "$BASE_DIR/SDK/billing/billing.yaml"
        log_warn "Created SDK/billing/billing.yaml from example (update admin.password & allow_ips)"
        copied_example=1
    fi
    if [ ! -f "$BASE_DIR/SDK/logd/logd.yaml" ] && [ -f "$BASE_DIR/SDK/logd/logd.yaml.example" ]; then
        cp "$BASE_DIR/SDK/logd/logd.yaml.example" "$BASE_DIR/SDK/logd/logd.yaml"
        log_warn "Created SDK/logd/logd.yaml from example (update web.password)"
        copied_example=1
    fi
    if [ ! -f "$BASE_DIR/SDK/hestia/hestia.env" ] && [ -f "$BASE_DIR/SDK/hestia/hestia.env.example" ]; then
        cp "$BASE_DIR/SDK/hestia/hestia.env.example" "$BASE_DIR/SDK/hestia/hestia.env"
        chmod 600 "$BASE_DIR/SDK/hestia/hestia.env"
        log_warn "Created SDK/hestia/hestia.env from example"
        copied_example=1
    fi
    [ "$copied_example" = 1 ] && log_warn "Review newly created SDK configs before exposing ports or enabling site push."
    log_ok "=== Setup complete ==="
}

# --- SDK ---

start_logd() {
    local dir="$BASE_DIR/SDK/logd"
    [ -x "$dir/logd" ] || { log_err "SDK/logd/logd missing"; return 1; }
    [ -f "$dir/logd.yaml" ] || { log_err "SDK/logd/logd.yaml missing (run ./servman.sh setup)"; return 1; }
    "$dir/logd" -c "$dir/logd.yaml" -check || return 1
    start_daemon "SDK logd" "$dir" "$dir/logs/stdout.log" "$RUN_DIR/sdk-logd.pid" "$dir/logd" -c "$dir/logd.yaml"
}

start_hestia() {
    local dir="$BASE_DIR/SDK/hestia"
    [ -x "$dir/hestia" ] || { log_err "SDK/hestia/hestia missing"; return 1; }
    local pidfile="$RUN_DIR/sdk-hestia.pid"
    if pid_alive "$pidfile"; then
        log_warn "SDK hestia already running (pid $(read_pid "$pidfile"))"
        return 0
    fi
    mkdir -p "$RUN_DIR" "$dir/logs" "$dir/events"
    (
        cd "$dir" || exit 1
        if [ -f "$dir/hestia.env" ]; then
            set -a
            # shellcheck disable=SC1091
            . "$dir/hestia.env"
            set +a
        fi
        setsid nohup "$dir/hestia" -listen 127.0.0.1:34567 -status 127.0.0.1:34568 -events "$dir/events" -log "$dir/logs/hestia.log" >> "$dir/logs/stdout.log" 2>&1 < /dev/null &
        echo $! > "$pidfile"
    )
    sleep 1
    if pid_alive "$pidfile"; then
        log_ok "SDK hestia started (pid $(read_pid "$pidfile"))"
    else
        rm -f "$pidfile"
        log_err "SDK hestia failed to start; see $dir/logs/hestia.log"
        return 1
    fi
}

start_billing() {
    local dir="$BASE_DIR/SDK/billing"
    [ -x "$dir/billing" ] || { log_err "SDK/billing/billing missing"; return 1; }
    [ -f "$dir/billing.yaml" ] || { log_err "SDK/billing/billing.yaml missing (run ./servman.sh setup)"; return 1; }
    "$dir/billing" -c "$dir/billing.yaml" -check || return 1
    start_daemon "SDK billing" "$dir" "$dir/logs/stdout.log" "$RUN_DIR/sdk-billing.pid" "$dir/billing" -c "$dir/billing.yaml"
}

start_sdk() {
    log_info "--- Starting SDK (logd, hestia, billing) ---"
    start_logd
    start_hestia
    start_billing
}

stop_sdk() {
    log_info "--- Stopping SDK ---"
    stop_daemon "SDK billing" "$RUN_DIR/sdk-billing.pid"
    stop_daemon "SDK hestia" "$RUN_DIR/sdk-hestia.pid"
    stop_daemon "SDK logd" "$RUN_DIR/sdk-logd.pid"
}

reload_billing() {
    local pid
    pid="$(read_pid "$RUN_DIR/sdk-billing.pid")"
    [ -n "$pid" ] || { log_warn "SDK billing is not running"; return 1; }
    kill -HUP "$pid" && log_ok "Sent SIGHUP to billing (pid $pid)"
}

# --- Server (cross / server1) ---

gogs_yaml_files() {
    local srv="$1"
    local gamedir="$BASE_DIR/$srv/game"
    shopt -s nullglob
    local files=("$gamedir"/gogs_line*.yaml)
    shopt -u nullglob
    if [ ${#files[@]} -eq 0 ] && [ -f "$gamedir/gogs.yaml" ]; then
        files=("$gamedir/gogs.yaml")
    fi
    if [ ${#files[@]} -gt 0 ]; then
        printf '%s\n' "${files[@]}" | sort
    fi
}

gogs_tag_of() {
    local yml="$1"
    local lid
    lid="$(awk -F: '/^[[:space:]]*line_id[[:space:]]*:/ { gsub(/[^0-9]/,"",$2); print $2; exit }' "$yml")"
    if [ -n "$lid" ]; then
        echo "line${lid}"
    else
        basename "$yml" .yaml
    fi
}

gogs_skillhost_port() {
    local yml="$1"
    awk -F: '/^[[:space:]]*skill_host[[:space:]]*:/ { gsub(/[^0-9]/,"",$NF); print $NF; exit }' "$yml"
}

start_net_srv() {
    local srv="$1"
    local netdir="$BASE_DIR/$srv/net"
    [ -x "$BIN_DIR/samnet" ] || { log_err "bin/samnet missing"; return 1; }
    [ -f "$netdir/samnet.yaml" ] || { log_err "$srv/net/samnet.yaml missing"; return 1; }
    start_daemon "$srv samnet" "$netdir" "$netdir/logs/stdout.log" "$RUN_DIR/${srv}-samnet.pid" "$BIN_DIR/samnet" -c "$netdir/samnet.yaml"
}

start_skillhost_for() {
    local srv="$1"
    local tag="$2"
    local port="$3"
    local gamedir="$BASE_DIR/$srv/game"
    [ -n "$port" ] || return 0
    [ -x "$BIN_DIR/skillhost" ] || { log_warn "bin/skillhost missing, skipping"; return 0; }
    [ -x "$gamedir/gs" ] || { log_warn "$srv/game/gs missing (run ./servman.sh setup), skipping skillhost"; return 0; }
    local pidfile="$RUN_DIR/${srv}-skillhost-${tag}.pid"
    if pid_alive "$pidfile"; then
        log_warn "$srv skillhost ($tag) already running (pid $(read_pid "$pidfile"))"
        return 0
    fi
    mkdir -p "$RUN_DIR" "$gamedir/logs"
    (
        cd "$gamedir" || exit 1
        LD_LIBRARY_PATH="$BIN_DIR:${LD_LIBRARY_PATH:-}" \
            setsid nohup "$BIN_DIR/skillhost" -listen "127.0.0.1:$port" -gs ./gs >> "$gamedir/logs/skillhost_${tag}.log" 2>&1 < /dev/null &
        echo $! > "$pidfile"
    )
    sleep 1
    if pid_alive "$pidfile"; then
        log_ok "$srv skillhost ($tag) started (pid $(read_pid "$pidfile"), port $port)"
    else
        rm -f "$pidfile"
        log_err "$srv skillhost ($tag) failed to start; see $gamedir/logs/skillhost_${tag}.log"
        return 1
    fi
}

start_gogs_lines() {
    local srv="$1"
    local gamedir="$BASE_DIR/$srv/game"
    [ -x "$BIN_DIR/gogs" ] || { log_err "bin/gogs missing"; return 1; }
    local yml
    while IFS= read -r yml; do
        [ -n "$yml" ] || continue
        local tag port
        tag="$(gogs_tag_of "$yml")"
        port="$(gogs_skillhost_port "$yml")"
        [ -n "$port" ] && start_skillhost_for "$srv" "$tag" "$port"
        start_daemon "$srv gogs ($tag)" "$gamedir" "$gamedir/logs/gogs_${tag}.log" "$RUN_DIR/${srv}-gogs-${tag}.pid" "$BIN_DIR/gogs" -config "$yml"
    done < <(gogs_yaml_files "$srv")
}

start_server_stack() {
    local srv="$1"
    log_info "--- Starting $srv (samnet, skillhost, gogs) ---"
    start_net_srv "$srv"
    start_gogs_lines "$srv"
}

stop_pid_glob() {
    local pattern="$1"
    local pf
    shopt -s nullglob
    for pf in $pattern; do
        stop_daemon "$(basename "$pf" .pid)" "$pf"
    done
    shopt -u nullglob
}

stop_server_stack() {
    local srv="$1"
    log_info "--- Stopping $srv ---"
    stop_pid_glob "$RUN_DIR/${srv}-gogs*.pid"
    stop_pid_glob "$RUN_DIR/${srv}-skillhost*.pid"
    stop_gs_lines "$srv"
    stop_daemon "$srv samnet" "$RUN_DIR/${srv}-samnet.pid"
}

# --- Optional legacy C++ gs lines ---

start_gs_lines() {
    local srv="$1"
    local only_line="${2:-}"
    local gamedir="$BASE_DIR/$srv/game"
    [ -x "$BIN_DIR/gs" ] || { log_err "bin/gs missing (run ./servman.sh setup)"; return 1; }
    mkdir -p "$RUN_DIR" "$gamedir/logs"
    ulimit -c unlimited 2>/dev/null || true
    local line_ids=()
    if [ -n "$only_line" ]; then
        line_ids=("$only_line")
    else
        local gscount
        gscount="$(awk -F= '/^[[:space:]]*gscount[[:space:]]*=/{gsub(/[^0-9]/,"",$2); print $2; exit}' "$gamedir/net.conf" 2>/dev/null || echo 1)"
        local i
        for i in $(seq 1 "$gscount"); do line_ids+=("$i"); done
    fi
    local lid
    for lid in "${line_ids[@]}"; do
        local conf="ext${lid}.conf"
        [ -f "$gamedir/$conf" ] || { log_warn "Skip $srv $conf (not found)"; continue; }
        local pidfile="$RUN_DIR/${srv}-gs-${lid}.pid"
        if pid_alive "$pidfile"; then
            log_warn "$srv C++ gs ext${lid} already running (pid $(read_pid "$pidfile"))"
            continue
        fi
        (
            cd "$gamedir" || exit 1
            MALLOC_ARENA_MAX=12 LD_LIBRARY_PATH="$BIN_DIR:${LD_LIBRARY_PATH:-}" \
                setsid nohup "$BIN_DIR/gs" gs.conf net.conf "$conf" >> "$gamedir/logs/gs_ext${lid}.log" 2>&1 < /dev/null &
            echo $! > "$pidfile"
        )
        sleep 1
        if pid_alive "$pidfile"; then
            log_ok "$srv C++ gs ext${lid} started (pid $(read_pid "$pidfile"))"
        else
            rm -f "$pidfile"
            log_err "$srv C++ gs ext${lid} failed; see $gamedir/logs/gs_ext${lid}.log"
        fi
    done
}

stop_gs_lines() {
    local srv="$1" pf
    shopt -s nullglob
    for pf in "$RUN_DIR/${srv}-gs-"*.pid; do
        local name
        name="$(basename "$pf" .pid)"
        stop_daemon "$name" "$pf"
    done
    shopt -u nullglob
}

# --- Lifecycle & Status ---

start_all() {
    start_sdk
    start_server_stack cross
    start_server_stack server1
}

stop_all() {
    stop_server_stack server1
    stop_server_stack cross
    stop_sdk
}

print_proc_line() {
    local label="$1" pf="$2" ports="${3:-}"
    local pid state pinfo=""
    pid="$(read_pid "$pf")"
    if [ -n "$pid" ]; then
        state="${GREEN}RUNNING${NC} (pid $pid)"
    else
        state="${RED}STOPPED${NC}"
    fi
    if [ -n "$ports" ]; then
        local p ok_list="" bad_list=""
        for p in $ports; do
            if port_open "$p"; then ok_list="$ok_list $p"; else bad_list="$bad_list $p"; fi
        done
        pinfo=" | ports:"
        [ -n "$ok_list" ] && pinfo="$pinfo ${GREEN}${ok_list# }${NC}"
        [ -n "$bad_list" ] && pinfo="$pinfo ${RED}down:${bad_list# }${NC}"
    fi
    printf "  %-22s %b%b\n" "$label" "$state" "$pinfo"
}

show_status() {
    echo -e "${YELLOW}=== gogs_server status ($BASE_DIR) ===${NC}"
    echo -e "${BLUE}-- SDK --${NC}"
    print_proc_line "logd"    "$RUN_DIR/sdk-logd.pid"    "11000 11003"
    print_proc_line "hestia"  "$RUN_DIR/sdk-hestia.pid"  "34567 34568"
    print_proc_line "billing" "$RUN_DIR/sdk-billing.pid" "10001 10002 10003"

        local srv
    for srv in cross server1; do
        local p_db p_gates
        if [ "$srv" = "cross" ]; then
            p_db="11400 11403 11600 11100 11300 11800 59900"
            p_gates="19000 19001 19002 19003 19004 19005"
        else
            p_db="21400 21403 21600 21100 21300 21800"
            p_gates="29000 29001 29002 29003 29004 29005"
        fi
        echo -e "${BLUE}-- $srv --${NC}"
        print_proc_line "$srv samnet" "$RUN_DIR/${srv}-samnet.pid" "$p_db"
        print_proc_line "$srv gates"  "$RUN_DIR/${srv}-samnet.pid" "$p_gates"
        local yml
        while IFS= read -r yml; do
            [ -n "$yml" ] || continue
            local tag port
            tag="$(gogs_tag_of "$yml")"
            port="$(gogs_skillhost_port "$yml")"
            [ -n "$port" ] && print_proc_line "$srv skillhost $tag" "$RUN_DIR/${srv}-skillhost-${tag}.pid" "$port"
            print_proc_line "$srv gogs $tag" "$RUN_DIR/${srv}-gogs-${tag}.pid" ""
        done < <(gogs_yaml_files "$srv")
        shopt -s nullglob
        local pf
        for pf in "$RUN_DIR/${srv}-gs-"*.pid; do
            print_proc_line "$(basename "$pf" .pid)" "$pf" ""
        done
        shopt -u nullglob
    done
    echo -e "${BLUE}-- Web UIs (localhost) --${NC}"
    echo "  billing: http://127.0.0.1:10003/  logd: http://127.0.0.1:11003/  hestia: http://127.0.0.1:34568/"
    echo "  cross samnet: http://127.0.0.1:11403/   server1 samnet: http://127.0.0.1:21403/"
}

show_logs() {
    local svc="${1:-server1-samnet}"
    case "$svc" in
        sdk-billing)    tail -n 50 "$BASE_DIR/SDK/billing/logs/billing.log" "$BASE_DIR/SDK/billing/logs/stdout.log" 2>/dev/null ;;
        sdk-logd)       tail -n 50 "$BASE_DIR/SDK/logd/logs/logd.log" "$BASE_DIR/SDK/logd/logs/stdout.log" 2>/dev/null ;;
        sdk-hestia)     tail -n 50 "$BASE_DIR/SDK/hestia/logs/hestia.log" "$BASE_DIR/SDK/hestia/logs/stdout.log" 2>/dev/null ;;
        cross-samnet)   tail -n 50 "$BASE_DIR/cross/net/logs/samnet.log" "$BASE_DIR/cross/net/logs/stdout.log" 2>/dev/null ;;
        cross-gogs)     tail -n 50 "$BASE_DIR/cross/game/logs"/gogs*.log 2>/dev/null ;;
        server1-samnet) tail -n 50 "$BASE_DIR/server1/net/logs/samnet.log" "$BASE_DIR/server1/net/logs/stdout.log" 2>/dev/null ;;
        server1-gogs)   tail -n 50 "$BASE_DIR/server1/game/logs"/gogs*.log 2>/dev/null ;;
        *) log_err "Unknown log target: $svc (try sdk-billing, sdk-logd, sdk-hestia, cross-samnet, cross-gogs, server1-samnet, server1-gogs)"; return 1 ;;
    esac
}

# --- Automated Checks & E2E Tests ---

check_proc_ports() {
    local label="$1" pf="$2" ports="${3:-}"
    local ok=0
    if ! pid_alive "$pf"; then
        log_err "  [FAIL] $label process stopped ($pf)"
        return 1
    fi
    local p
    for p in $ports; do
        if ! port_open "$p"; then
            log_err "  [FAIL] $label port $p not listening"
            ok=1
        fi
    done
    if [ "$ok" -eq 0 ]; then
        log_ok "  [PASS] $label (pid $(read_pid "$pf"))"
    fi
    return "$ok"
}

check_server() {
    log_info "=== Running post-deploy checks ($BASE_DIR) ==="
    local fail=0

    log_info "-- Processes & ports --"
    check_proc_ports "SDK logd"       "$RUN_DIR/sdk-logd.pid"       "11000 11003" || fail=1
    check_proc_ports "SDK hestia"     "$RUN_DIR/sdk-hestia.pid"     "34567 34568" || fail=1
    check_proc_ports "SDK billing"    "$RUN_DIR/sdk-billing.pid"    "10001 10002 10003" || fail=1
    check_proc_ports "cross samnet"   "$RUN_DIR/cross-samnet.pid"   "11400 11600 11100 11300 59900" || fail=1
    check_proc_ports "server1 samnet" "$RUN_DIR/server1-samnet.pid" "21400 21600 21100 21300 29000" || fail=1

    local srv yml tag port pf
    for srv in cross server1; do
        while IFS= read -r yml; do
            [ -n "$yml" ] || continue
            tag="$(gogs_tag_of "$yml")"
            port="$(gogs_skillhost_port "$yml")"
            [ -n "$port" ] && { check_proc_ports "$srv skillhost $tag" "$RUN_DIR/${srv}-skillhost-${tag}.pid" "$port" || fail=1; }
            check_proc_ports "$srv gogs $tag" "$RUN_DIR/${srv}-gogs-${tag}.pid" "" || fail=1
        done < <(gogs_yaml_files "$srv")
        shopt -s nullglob
        for pf in "$RUN_DIR/${srv}-gs-"*.pid; do
            check_proc_ports "$(basename "$pf" .pid)" "$pf" "" || fail=1
        done
        shopt -u nullglob
    done

    log_info "-- Recent logs scan --"
    local logf hits pattern='LoadFromDB failed|panic:|Segmentation fault|execute error 13'
    local log_files=(
        "$BASE_DIR/cross/net/logs/samnet.log"
        "$BASE_DIR/server1/net/logs/samnet.log"
        "$BASE_DIR/server1/game/logs/gs_ext1.log"
    )
    shopt -s nullglob
    log_files+=(
        "$BASE_DIR/cross/game/logs"/skillhost_*.log
        "$BASE_DIR/cross/game/logs"/gogs_*.log
        "$BASE_DIR/server1/game/logs"/skillhost_*.log
        "$BASE_DIR/server1/game/logs"/gogs_*.log
    )
    shopt -u nullglob
    for logf in "${log_files[@]}"; do
        [ -f "$logf" ] || continue
        local slice
        if [[ "$logf" == *samnet.log ]]; then
            slice="$(awk '/samnet\[db\] ready:/{buf=""} {buf=buf $0 "\n"} END{printf "%s", buf}' "$logf")"
        elif [[ "$logf" == *gs_ext1.log ]]; then
            slice="$(awk '/TRACE : LineDBClient:OnAddSession/{buf=""} {buf=buf $0 "\n"} END{printf "%s", buf}' "$logf")"
        else
            slice="$(tail -n 200 "$logf")"
        fi
        hits="$(printf '%s\n' "$slice" | grep -E "$pattern" | head -n 5 || true)"
        if [ -n "$hits" ]; then
            log_err "  [FAIL] ${logf#$BASE_DIR/}:"
            printf '%s\n' "$hits" | sed 's/^/         /'
            fail=1
        else
            log_ok "  [PASS] ${logf#$BASE_DIR/} clean"
        fi
    done

    if [ -x "$BIN_DIR/e2etest" ]; then
        log_info "-- Live smoke test (e2etest -mode smoke) --"
        if ! "$BIN_DIR/e2etest" -mode smoke "$@"; then
            fail=1
        fi
    else
        log_warn "bin/e2etest not found; skipping live smoke test"
    fi

    if [ "$fail" -eq 0 ]; then
        log_ok "=== CHECK PASSED ==="
        return 0
    fi
    log_err "=== CHECK FAILED ==="
    return 1
}

test_server() {
    if [ ! -x "$BIN_DIR/e2etest" ]; then
        log_err "bin/e2etest missing"
        return 1
    fi
    log_info "=== Running live e2e tests (e2etest -mode full) ==="
    "$BIN_DIR/e2etest" -mode full "$@"
}

menu() {
    while true; do
        echo -e "\n${YELLOW}--- SAM v2 Release Manager ($BASE_DIR) ---${NC}"
        echo "1. Status"
        echo "2. Setup (permissions, unpack gs.gz, symlinks, example configs)"
        echo "3. Start ALL (SDK -> cross -> server1)"
        echo "4. Stop ALL (server1 -> cross -> SDK)"
        echo "5. Restart ALL"
        echo "6. Start SDK        7. Stop SDK       8. Reload billing Charge.xml"
        echo "9. Start cross     10. Stop cross"
        echo "11. Start server1  12. Stop server1"
        echo "13. Start C++ gs lines (cross/server1)   14. Stop C++ gs lines"
        echo "15. Billingctl status / attention orders"
        echo "16. Check (processes, ports, logs + smoke e2e)"
        echo "17. Test (full live e2e suite)"
        echo "q. Exit"
        read -r -p "Select: " ch
        case "$ch" in
            1) show_status ;;
            2) setup_release ;;
            3) start_all ;;
            4) stop_all ;;
            5) stop_all; sleep 2; start_all ;;
            6) start_sdk ;;
            7) stop_sdk ;;
            8) reload_billing ;;
            9) start_server_stack cross ;;
            10) stop_server_stack cross ;;
            11) start_server_stack server1 ;;
            12) stop_server_stack server1 ;;
            13)
                read -r -p "Server (cross/server1): " s
                read -r -p "Line number (empty = all from net.conf): " l
                [ "$s" = "cross" ] || [ "$s" = "server1" ] && start_gs_lines "$s" "$l" || log_err "Use cross or server1"
                ;;
            14)
                read -r -p "Server (cross/server1): " s
                [ "$s" = "cross" ] || [ "$s" = "server1" ] && stop_gs_lines "$s" || log_err "Use cross or server1"
                ;;
            15)
                (cd "$BASE_DIR/SDK/billing" && ./billingctl -c billing.yaml status && ./billingctl -c billing.yaml orders attention)
                ;;
            16) check_server ;;
            17) test_server ;;
            q|Q) exit 0 ;;
            *) log_err "Unknown option" ;;
        esac
    done
}

usage() {
    cat <<EOF
Usage: $0 [command]
  (no args)              Interactive menu
  setup                  chmod, unpack bin/gs.gz, create symlinks & example configs
  status                 Show PIDs and listening ports
  start | stop | restart Start/stop SDK -> cross -> server1
  start-sdk | stop-sdk   Manage SDK services (logd, hestia, billing)
  start-cross | stop-cross
  start-server1 | stop-server1
  start-gs <cross|server1> [line]   Start legacy C++ gs line(s)
  stop-gs  <cross|server1>          Stop legacy C++ gs line(s)
  reload-billing         Send SIGHUP to billing to reload Charge.xml
  check [e2etest flags]  Verify processes, ports, recent logs and run smoke e2e
  test [e2etest flags]   Run full live e2e suite (bin/e2etest -mode full)
  logs <svc>             Tail logs (sdk-billing, cross-samnet, server1-samnet, ...)
EOF
}

case "${1:-}" in
    "")            menu ;;
    setup)         setup_release ;;
    status)        show_status ;;
    start)         start_all ;;
    stop)          stop_all ;;
    restart)       stop_all; sleep 2; start_all ;;
    start-sdk)     start_sdk ;;
    stop-sdk)      stop_sdk ;;
    start-cross)   start_server_stack cross ;;
    stop-cross)    stop_server_stack cross ;;
    start-server1) start_server_stack server1 ;;
    stop-server1)  stop_server_stack server1 ;;
    start-gs)      [ "${2:-}" = "cross" ] || [ "${2:-}" = "server1" ] || { usage; exit 1; }; start_gs_lines "$2" "${3:-}" ;;
    stop-gs)       [ "${2:-}" = "cross" ] || [ "${2:-}" = "server1" ] || { usage; exit 1; }; stop_gs_lines "$2" ;;
    reload-billing) reload_billing ;;
    check)         shift; check_server "$@" ;;
    test)          shift; test_server "$@" ;;
    logs)          show_logs "${2:-server1-samnet}" ;;
    -h|--help|help) usage ;;
    *)             usage; exit 1 ;;
esac
