package session

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"
)

var slot = regexp.MustCompile(`\{[a-z_]+\}`)

func slots(s string) []string {
	found := slot.FindAllString(s, -1)
	slices.Sort(found)
	return found
}

// TestTextsMatchThePage: the page shows the server's messages from its
// language files, so en.json must say what the server says, and every
// language must have every key, with the same {slots}.
func TestTextsMatchThePage(t *testing.T) {
	files, _ := filepath.Glob("../../web/static/lang/*.json")
	if len(files) < 2 {
		t.Fatalf("language files not found: %v", files)
	}
	read := func(path string) map[string]string {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var texts map[string]string
		if err := json.Unmarshal(data, &texts); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		return texts
	}
	en := read("../../web/static/lang/en.json")
	for code, sentence := range texts {
		if en["server."+code] != sentence {
			t.Errorf("en.json server.%s = %q, the server says %q", code, en["server."+code], sentence)
		}
	}
	for _, path := range files {
		other := read(path)
		for key, sentence := range en {
			translated, ok := other[key]
			if !ok {
				t.Errorf("%s: missing %q", filepath.Base(path), key)
				continue
			}
			if !slices.Equal(slots(sentence), slots(translated)) {
				t.Errorf("%s %s: slots %v, English has %v", filepath.Base(path), key, slots(translated), slots(sentence))
			}
		}
		for key := range other {
			if _, ok := en[key]; !ok {
				t.Errorf("%s: %q is not in en.json", filepath.Base(path), key)
			}
		}
	}
}

func TestProblemCarriesCodeAndEnglish(t *testing.T) {
	m := problem("already_connected", "a", 1, "b", 2)[0]
	if m["code"] != "already_connected" || m["message"] != "Vertices 1 and 2 are already connected." {
		t.Fatalf("%v", m)
	}
	if args := m["args"].(Message); args["a"] != "1" || args["b"] != "2" {
		t.Fatalf("args %v", args)
	}
}
