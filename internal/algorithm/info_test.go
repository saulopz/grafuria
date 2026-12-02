package algorithm

import (
	"strings"
	"testing"
)

func TestReadInfo(t *testing.T) {
	if info, err := ReadInfo(newAlgorithm(t, "none", map[string]string{"main.lua": ""})); err != nil || info != (Info{}) {
		t.Fatalf("no algorithm.json: %+v %v", info, err)
	}
	dir := newAlgorithm(t, "ok", map[string]string{InfoFile: `{"description": "Finds cycles.", "check": "hamiltonian"}`})
	if info, err := ReadInfo(dir); err != nil || info.Description != "Finds cycles." || info.Check != "hamiltonian" {
		t.Fatalf("%+v %v", info, err)
	}
	bad := map[string]string{
		`{"descripton": "typo"}`: `unknown field "descripton"`,
		`{"check": "eulerian"}`:  `check "eulerian" is not known`,
		`{"check": `:             InfoFile,
	}
	for content, want := range bad {
		_, err := ReadInfo(newAlgorithm(t, "bad", map[string]string{InfoFile: content}))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v, want %q", content, err, want)
		}
	}
}

// Every algorithm of the project has a description, and the ones about
// Hamiltonian cycles ask for the check.
func TestProjectAlgorithmsDescribeThemselves(t *testing.T) {
	hamiltonian := map[string]bool{"walk": true, "hamilton-brute": true, "nemertea": true}
	for _, name := range List("algorithms") {
		info, err := ReadInfo("algorithms/" + name)
		if err != nil || info.Description == "" {
			t.Errorf("%s: %+v %v", name, info, err)
		}
		if (info.Check == "hamiltonian") != hamiltonian[name] {
			t.Errorf("%s: check %q", name, info.Check)
		}
	}
}
