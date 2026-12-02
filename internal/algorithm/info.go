package algorithm

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// InfoFile is the optional file, next to main.lua, that tells Grafuria
// about the algorithm (not its parameters, which are in ParamsFile):
//
//	{
//	    "description": "What it does, where it comes from, how to cite it.",
//	    "check": "hamiltonian"
//	}
const InfoFile = "algorithm.json"

// Info is the content of InfoFile.
type Info struct {
	// Description is free text shown by the interface (the ⓘ button).
	Description string `json:"description,omitempty"`
	// Check asks for a check of the black (ACTIVE) edges at the end of
	// each run, shown in the summary: "hamiltonian" (do they form a
	// Hamiltonian cycle or path?). Empty: no check.
	Check string `json:"check,omitempty"`
}

// Checks are the values accepted in Info.Check.
var Checks = []string{"hamiltonian"}

// ReadInfo reads InfoFile from the algorithm folder dir. A missing file
// is not an error: it gives an empty Info. Unknown fields and unknown
// checks are errors, so that a typo does not go unnoticed.
func ReadInfo(dir string) (Info, error) {
	var info Info
	data, err := os.ReadFile(filepath.Join(dir, InfoFile))
	if errors.Is(err, os.ErrNotExist) {
		return info, nil
	}
	if err != nil {
		return info, err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&info); err != nil {
		return Info{}, fmt.Errorf("%s: %w", InfoFile, err)
	}
	if info.Check != "" && info.Check != "hamiltonian" {
		return Info{}, fmt.Errorf("%s: check %q is not known (use %q, or leave it out)", InfoFile, info.Check, Checks[0])
	}
	return info, nil
}
