package ctrl

import (
	"bufio"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"log"
	"os"
	"strconv"
	"strings"
	"time"
)

// AuthChecker implements exact ctrlext.c token signature verification and MatrixPasswd policy.
type AuthChecker struct {
	enabled     bool
	secrets     [][]byte
	enforce     bool
	allowMatrix bool
}

// NewPermissiveAuthChecker returns a checker that allows logins (used when no ctrlext.conf is provided).
func NewPermissiveAuthChecker() *AuthChecker {
	return &AuthChecker{enabled: false, allowMatrix: true}
}

// LoadCtrlExt reads ctrlext.conf matching /data/ctrlext/src/ctrlext.c behavior.
func LoadCtrlExt(path string) (*AuthChecker, error) {
	if strings.TrimSpace(path) == "" {
		return NewPermissiveAuthChecker(), nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	ac := &AuthChecker{
		enabled:     true,
		enforce:     true,
		allowMatrix: false,
	}
	var sec1, sec2 string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		eq := strings.IndexByte(line, '=')
		if eq <= 0 {
			continue
		}
		k := strings.TrimSpace(line[:eq])
		v := strings.TrimSpace(line[eq+1:])
		switch k {
		case "secret":
			sec1 = v
		case "secret2":
			sec2 = v
		case "mode":
			ac.enforce = strings.EqualFold(v, "enforce")
		case "allow_matrix":
			ac.allowMatrix = (v == "1" || strings.EqualFold(v, "true"))
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if sec1 != "" {
		ac.secrets = append(ac.secrets, []byte(sec1))
	}
	if sec2 != "" {
		ac.secrets = append(ac.secrets, []byte(sec2))
	}
	log.Printf("ctrl[ctrlext] loaded %s: mode=%s allow_matrix=%v secrets=%d",
		path, map[bool]string{true: "enforce", false: "log"}[ac.enforce], ac.allowMatrix, len(ac.secrets))
	return ac, nil
}

// AllowMatrix reports whether legacy MatrixPasswd name/password login is permitted.
func (a *AuthChecker) AllowMatrix() bool {
	if a == nil || !a.enabled {
		return true
	}
	return a.allowMatrix || !a.enforce
}

// VerifyCommonAuth validates uid and signed 64-hex token per ctrlext.c:
// token = exp(8 hex) + nonce(8 hex) + mac(48 hex),
// mac   = first 24 bytes of HMAC-SHA256(secret, uid + "|" + lowercase(exp+nonce)).
func (a *AuthChecker) VerifyCommonAuth(uid, token []byte, now time.Time) (allow bool, reason string) {
	if a == nil || !a.enabled {
		return true, ""
	}
	reason = checkSignedToken(uid, token, a.secrets, now)
	if reason == "" {
		return true, ""
	}
	if !a.enforce {
		log.Printf("ctrl[ctrlext] would refuse (mode=log) CommonAuth uid=%q: %s", printableSafe(uid), reason)
		return true, reason
	}
	log.Printf("ctrl[ctrlext] REFUSED CommonAuth uid=%q: %s", printableSafe(uid), reason)
	return false, reason
}

func checkSignedToken(uid, tok []byte, secrets [][]byte, now time.Time) string {
	if len(uid) == 0 || len(uid) > 128 {
		return "bad uid"
	}
	if len(tok) != 64 {
		return "token is not a signed token (old token? re-login on the site)"
	}
	for _, b := range tok {
		if !isHexChar(b) {
			return "token is not hex"
		}
	}
	expU64, err := strconv.ParseUint(string(tok[:8]), 16, 32)
	if err != nil {
		return "token is not hex"
	}
	nowUnix := now.Unix()
	if int64(expU64) < nowUnix {
		return "token expired"
	}
	if int64(expU64) > nowUnix+400*86400 {
		return "token expiry too far"
	}

	gotMAC, err := hex.DecodeString(string(tok[16:64]))
	if err != nil || len(gotMAC) != 24 {
		return "token is not hex"
	}

	msg := make([]byte, len(uid)+1+16)
	copy(msg, uid)
	msg[len(uid)] = '|'
	for i := 0; i < 16; i++ {
		c := tok[i]
		if c >= 'A' && c <= 'F' {
			c += 32
		}
		msg[len(uid)+1+i] = c
	}

	for _, sec := range secrets {
		if len(sec) == 0 {
			continue
		}
		hm := hmac.New(sha256.New, sec)
		_, _ = hm.Write(msg)
		digest := hm.Sum(nil)
		if subtle.ConstantTimeCompare(digest[:24], gotMAC) == 1 {
			return ""
		}
	}
	return "bad signature"
}

func isHexChar(b byte) bool {
	return (b >= '0' && b <= '9') || (b >= 'a' && b <= 'f') || (b >= 'A' && b <= 'F')
}

func printableSafe(b []byte) string {
	out := make([]byte, len(b))
	for i, c := range b {
		if c < 32 || c > 126 {
			out[i] = '?'
		} else {
			out[i] = c
		}
	}
	return string(out)
}
