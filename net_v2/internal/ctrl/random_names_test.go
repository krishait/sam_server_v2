package ctrl

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadRandomNames(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "male_names.txt"), []byte("\ufeffБогдан\r\nОстап\r\n\r\nОстап\r\n"+strings.Repeat("Я", 30)+"\r\n"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "female_names.txt"), []byte("Леся\nМарта\n"), 0o644)

	male, female := loadRandomNames(dir, "male_names.txt", "female_names.txt", "", 48)
	if strings.Join(male, ",") != "Богдан,Остап" || len(female) != 2 {
		t.Fatalf("male=%q female=%q", male, female)
	}

	// name_neuter: a random line of it is appended, as in the original.
	_ = os.WriteFile(filepath.Join(dir, "neuter.txt"), []byte("Світлий\n"), 0o644)
	male, _ = loadRandomNames(dir, "male_names.txt", "", "neuter.txt", 48)
	if len(male) != 2 || male[0] != "БогданСвітлий" {
		t.Fatalf("with neuter: %q", male)
	}

	if m, f := loadRandomNames(dir, "missing.txt", "", "", 48); m != nil || f != nil {
		t.Fatal("missing file gave names")
	}
}

func TestPickNames(t *testing.T) {
	list := []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k", "l"}
	got := pickNames(list, 10)
	seen := map[string]bool{}
	for _, n := range got {
		if seen[n] {
			t.Fatalf("duplicate %q in %v", n, got)
		}
		seen[n] = true
	}
	if len(got) != 10 || len(pickNames(list[:3], 10)) != 3 || len(pickNames(nil, 10)) != 0 {
		t.Fatalf("sizes: %v", got)
	}
}
