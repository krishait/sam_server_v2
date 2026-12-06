// gsbot is a headless game client for test servers.
//
//	gsbot -gate 127.0.0.1:29000 -uid test1 -token XXX [-role 0] [-line 0] [-script bot.txt] [-replay session.txt] [-show all|none|name,name]
//
// Script lines (one command per line, # comments):
//
//	wait 2s                         pause
//	send cast_skill {"skill_id":1}   gs command by spec name with JSON fields
//	raw 0900...                      raw gs command bytes (hex)
//	move 100.5 20 300.25             player_move to a point
//	logout                           send logout and stop
//
// Replay file: lines "<milliseconds from start> <hex>" (export from the admin
// page "Команди gs"); commands are re-sent with the original timing.
package main

import (
	"bufio"
	"context"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"time"

	"samnet/internal/gsbot"
	"samnet/internal/gsproto"
	"samnet/internal/uproto"
)

func main() {
	addr := flag.String("gate", "127.0.0.1:29000", "gate address")
	uid := flag.String("uid", "", "account uid")
	token := flag.String("token", "", "login token")
	channel := flag.Int("channel", 1, "channel id")
	role := flag.Int64("role", 0, "role id (0 = first role)")
	line := flag.Int("line", 0, "line id (0 = first line)")
	script := flag.String("script", "", "script file")
	replay := flag.String("replay", "", "replay file (ms hex per line)")
	show := flag.String("show", "all", "print received gs commands: all, none, or comma-separated names/ids")
	stay := flag.Duration("stay", 0, "stay online this long after the script (0 = until Ctrl+C when no script)")
	flag.Parse()
	if *uid == "" {
		log.Fatal("-uid is required")
	}

	bot, err := gsbot.Dial(gsbot.Config{Addr: *addr, UID: *uid, Token: *token, ChannelID: int32(*channel), Logf: log.Printf})
	if err != nil {
		log.Fatal(err)
	}
	defer bot.Close()
	if err := bot.Login(); err != nil {
		log.Fatalf("login: %v", err)
	}
	for _, r := range bot.Roles {
		log.Printf("role %d level %d prof %d name %s", r.Id, r.Level, r.Prof, utf16le(r.Name))
	}
	if err := bot.EnterWorld(*role, int32(*line)); err != nil {
		log.Fatalf("enter world: %v", err)
	}

	filter := map[string]bool{}
	for _, s := range strings.Split(*show, ",") {
		if s = strings.TrimSpace(s); s != "" {
			filter[s] = true
		}
	}
	out := json.NewEncoder(os.Stdout)
	start := time.Now()
	bot.OnS2C = func(m *gsproto.Msg) {
		if filter["none"] || !(filter["all"] || filter[m.Name] || filter[strconv.Itoa(int(m.ID))]) {
			return
		}
		_ = out.Encode(map[string]any{"t": time.Since(start).Milliseconds(), "msg": m})
	}
	bot.OnFrame = func(typeID uint32, payload []byte) {
		if typeID != uproto.TypePingCounter {
			log.Printf("gate frame %d %s (%d bytes)", typeID, uproto.NameByID(typeID), len(payload))
		}
	}
	bot.Track() // world model for the "state" script command

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	runErr := make(chan error, 1)
	go func() { runErr <- bot.Run(ctx) }()

	pos := [3]float64{float64(bot.World.X), float64(bot.World.Y), float64(bot.World.Z)}
	if *replay != "" {
		if err := doReplay(ctx, bot, *replay); err != nil {
			log.Printf("replay: %v", err)
		}
	}
	if *script != "" {
		if err := doScript(ctx, bot, *script, &pos); err != nil {
			log.Printf("script: %v", err)
		}
	}
	if *script != "" || *replay != "" {
		if *stay == 0 {
			*stay = 3 * time.Second
		}
		select {
		case <-time.After(*stay):
		case <-ctx.Done():
		case err := <-runErr:
			log.Printf("connection closed: %v", err)
		}
		return
	}
	select {
	case <-ctx.Done():
	case err := <-runErr:
		log.Printf("connection closed: %v", err)
	}
}

func utf16le(b []byte) string {
	r := make([]rune, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		c := rune(b[i]) | rune(b[i+1])<<8
		if c == 0 {
			break
		}
		r = append(r, c)
	}
	return string(r)
}

func doScript(ctx context.Context, bot *gsbot.Bot, path string, pos *[3]float64) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	n := 0
	for sc.Scan() {
		n++
		ln := strings.TrimSpace(sc.Text())
		if ln == "" || strings.HasPrefix(ln, "#") {
			continue
		}
		if ctx.Err() != nil {
			return nil
		}
		cmd, rest, _ := strings.Cut(ln, " ")
		rest = strings.TrimSpace(rest)
		var err error
		switch cmd {
		case "wait":
			d, perr := time.ParseDuration(rest)
			if perr != nil {
				return fmt.Errorf("line %d: %v", n, perr)
			}
			select {
			case <-time.After(d):
			case <-ctx.Done():
			}
		case "send":
			name, js, _ := strings.Cut(rest, " ")
			vals := map[string]any{}
			if strings.TrimSpace(js) != "" {
				d := json.NewDecoder(strings.NewReader(js))
				d.UseNumber()
				if err := d.Decode(&vals); err != nil {
					return fmt.Errorf("line %d: %v", n, err)
				}
			}
			err = bot.Send(name, vals)
		case "raw":
			b, herr := hex.DecodeString(strings.ReplaceAll(rest, " ", ""))
			if herr != nil {
				return fmt.Errorf("line %d: %v", n, herr)
			}
			err = bot.SendRaw(b)
		case "move":
			var x, y, z float64
			if _, serr := fmt.Sscan(rest, &x, &y, &z); serr != nil {
				return fmt.Errorf("line %d: %v", n, serr)
			}
			err = bot.Send("player_move", map[string]any{"info": map[string]any{
				"pos_x": x, "pos_y": y, "pos_z": z, "world_tid": bot.World.WorldTid, "use_time": 500, "speed": 500}})
			*pos = [3]float64{x, y, z}
		case "logout":
			err = bot.Send("logout", nil)
		case "chat": // chat <channel> <text>
			chS, text, _ := strings.Cut(rest, " ")
			ch, cerr := strconv.Atoi(chS)
			if cerr != nil {
				return fmt.Errorf("line %d: %v", n, cerr)
			}
			err = bot.Chat(uint8(ch), text)
		case "select", "hello": // select <id> / hello <npc id>
			id, perr := strconv.ParseInt(rest, 10, 64)
			if perr != nil {
				return fmt.Errorf("line %d: %v", n, perr)
			}
			if cmd == "select" {
				err = bot.SelectTarget(id)
			} else {
				err = bot.Hello(id)
			}
		case "skill": // skill <skill id> <target id>
			var sk uint16
			var target int64
			if _, serr := fmt.Sscan(rest, &sk, &target); serr != nil {
				return fmt.Errorf("line %d: %v", n, serr)
			}
			err = bot.CastSkill(sk, target, float32(pos[0]), float32(pos[1]), float32(pos[2]))
		case "inventory": // inventory <location>
			loc, perr := strconv.Atoi(rest)
			if perr != nil {
				return fmt.Errorf("line %d: %v", n, perr)
			}
			err = bot.GetInventory(uint8(loc))
		case "property":
			err = bot.SelfProperty()
		case "state": // print what the bot knows about the world
			js, _ := json.Marshal(bot.State().Snapshot())
			fmt.Println(string(js))
		default:
			return fmt.Errorf("line %d: unknown command %q", n, cmd)
		}
		if err != nil {
			return fmt.Errorf("line %d: %v", n, err)
		}
	}
	return sc.Err()
}

func doReplay(ctx context.Context, bot *gsbot.Bot, path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	start := time.Now()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		ln := strings.TrimSpace(sc.Text())
		if ln == "" || strings.HasPrefix(ln, "#") {
			continue
		}
		msS, hx, ok := strings.Cut(ln, " ")
		if !ok {
			continue
		}
		ms, err := strconv.ParseInt(msS, 10, 64)
		if err != nil {
			continue
		}
		b, err := hex.DecodeString(strings.TrimSpace(hx))
		if err != nil || len(b) < 2 {
			continue
		}
		if wait := time.Until(start.Add(time.Duration(ms) * time.Millisecond)); wait > 0 {
			select {
			case <-time.After(wait):
			case <-ctx.Done():
				return nil
			}
		}
		if err := bot.SendRaw(b); err != nil {
			return err
		}
	}
	return sc.Err()
}
