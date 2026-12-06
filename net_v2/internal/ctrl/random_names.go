package ctrl

// Random role names from files, as RandomNameMgr::Load in the original ctrl:
// name_male / name_female in [GeneralServer] of ctrl gamesys.conf, paths
// relative to the folder of gamesys.conf. UTF-8, one name per line (a BOM
// and \r are fine). When name_neuter is set too, each line of the male/female
// file gets a random line of that file appended (the original's behaviour);
// without it every line is a whole name. Names longer than max_name_len bytes
// are skipped. With no names loaded the built-in generator is used.

import (
	"log"
	"math/rand/v2"
	"os"
	"strings"
)

func readNameLines(path string) ([]string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	s := strings.TrimPrefix(string(b), "\ufeff")
	var out []string
	for _, ln := range strings.Split(s, "\n") {
		if ln = strings.TrimSpace(ln); ln != "" {
			out = append(out, ln)
		}
	}
	return out, nil
}

func loadRandomNames(baseDir, maleFile, femaleFile, neuterFile string, maxLen int) (male, female []string) {
	var suffixes []string
	if f := strings.TrimSpace(neuterFile); f != "" {
		var err error
		if suffixes, err = readNameLines(resolveRel(baseDir, f)); err != nil {
			log.Printf("ctrl config: name_neuter %q: %v", f, err)
		}
	}
	load := func(key, f string) []string {
		f = strings.TrimSpace(f)
		if f == "" {
			return nil
		}
		lines, err := readNameLines(resolveRel(baseDir, f))
		if err != nil {
			log.Printf("ctrl config: %s %q not loaded (%v), built-in random names are used", key, f, err)
			return nil
		}
		out := make([]string, 0, len(lines))
		seen := make(map[string]struct{}, len(lines))
		for _, ln := range lines {
			name := ln
			if len(suffixes) > 0 {
				name += suffixes[rand.IntN(len(suffixes))]
			}
			if maxLen > 0 && len(name) > maxLen {
				continue
			}
			if _, dup := seen[name]; dup {
				continue
			}
			seen[name] = struct{}{}
			out = append(out, name)
		}
		log.Printf("ctrl config: %s: %d random names from %s", key, len(out), f)
		return out
	}
	return load("name_male", maleFile), load("name_female", femaleFile)
}

// pickNames returns up to n different random names from list.
func pickNames(list []string, n int) []string {
	if len(list) <= n {
		out := append([]string(nil), list...)
		rand.Shuffle(len(out), func(i, j int) { out[i], out[j] = out[j], out[i] })
		return out
	}
	out := make([]string, 0, n)
	seen := make(map[int]struct{}, n)
	for len(out) < n {
		i := rand.IntN(len(list))
		if _, ok := seen[i]; ok {
			continue
		}
		seen[i] = struct{}{}
		out = append(out, list[i])
	}
	return out
}
