package logd

import (
	"bufio"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

type SearchReq struct {
	Day   string   `json:"day"`
	Files []string `json:"files"` // file names in the day folder, e.g. chat.log or chat.log.gz; empty = all
	Query string   `json:"q"`     // all words must be present (case-insensitive)
	Limit int      `json:"limit"`
	Tail  bool     `json:"tail"` // newest matches (default) vs first matches
}

type Hit struct {
	File string `json:"file"`
	Line string `json:"line"`
}

type SearchRes struct {
	Hits      []Hit `json:"hits"`
	Scanned   int64 `json:"scanned_bytes"`
	Truncated bool  `json:"truncated"`
}

func Search(ctx context.Context, root string, req SearchReq) (SearchRes, error) {
	var res SearchRes
	if !isDay(req.Day) {
		return res, errors.New("bad day")
	}
	if req.Limit <= 0 || req.Limit > 5000 {
		req.Limit = 500
	}
	dir := filepath.Join(root, req.Day)
	files := req.Files
	if len(files) == 0 {
		ents, err := os.ReadDir(dir)
		if err != nil {
			return res, err
		}
		for _, e := range ents {
			if !e.IsDir() {
				files = append(files, e.Name())
			}
		}
	}
	words := strings.Fields(strings.ToLower(req.Query))
	ring := make([]Hit, 0, req.Limit)
	pos := 0
	for _, name := range files {
		if name != filepath.Base(name) || strings.HasPrefix(name, ".") {
			return res, errors.New("bad file name")
		}
		f, err := os.Open(filepath.Join(dir, name))
		if err != nil {
			continue
		}
		var rd io.Reader = f
		if strings.HasSuffix(name, ".gz") {
			zr, err := gzip.NewReader(f)
			if err != nil {
				f.Close()
				continue
			}
			rd = zr
		}
		sc := bufio.NewScanner(rd)
		sc.Buffer(make([]byte, 64<<10), 1<<20)
		n := 0
		for sc.Scan() {
			line := sc.Text()
			res.Scanned += int64(len(line) + 1)
			if n++; n%20000 == 0 && ctx.Err() != nil {
				f.Close()
				res.Truncated = true
				res.Hits = order(ring, pos)
				return res, ctx.Err()
			}
			if !matches(line, words) {
				continue
			}
			h := Hit{File: name, Line: line}
			if len(ring) < req.Limit {
				ring = append(ring, h)
				continue
			}
			res.Truncated = true
			if !req.Tail {
				break
			}
			ring[pos] = h
			pos = (pos + 1) % req.Limit
		}
		f.Close()
		if res.Truncated && !req.Tail {
			break
		}
	}
	res.Hits = order(ring, pos)
	return res, nil
}

func order(ring []Hit, pos int) []Hit {
	if pos == 0 {
		return ring
	}
	return append(append([]Hit{}, ring[pos:]...), ring[:pos]...)
}

func matches(line string, words []string) bool {
	if len(words) == 0 {
		return true
	}
	l := strings.ToLower(line)
	for _, w := range words {
		if !strings.Contains(l, w) {
			return false
		}
	}
	return true
}
