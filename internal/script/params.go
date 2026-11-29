package script

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Parameter of a script, from the .json file with the same name:
//
//	{ "deep": 7, "deep_min": 1, "deep_max": 20, "cycle": true }
//
// gives deep (7, limits 1..20) and cycle (true). Values are bool, float64
// (JSON numbers) or string.
type Parameter struct {
	Name     string
	Value    any
	Min, Max *float64 // limits, for numbers that have *_min / *_max
}

// ParametersFile returns the .json file of a script.
func ParametersFile(scriptPath string) string {
	return strings.TrimSuffix(scriptPath, filepath.Ext(scriptPath)) + ".json"
}

// ReadParameters reads the parameters of a script in file order. A script
// without .json has no parameters.
func ReadParameters(scriptPath string) ([]Parameter, error) {
	data, err := os.ReadFile(ParametersFile(scriptPath))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	keys, values, err := orderedObject(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", ParametersFile(scriptPath), err)
	}
	var params []Parameter
	for _, key := range keys {
		if strings.HasSuffix(key, "_min") || strings.HasSuffix(key, "_max") {
			continue
		}
		p := Parameter{Name: key, Value: values[key]}
		if lo, ok := values[key+"_min"].(float64); ok {
			p.Min = &lo
		}
		if hi, ok := values[key+"_max"].(float64); ok {
			p.Max = &hi
		}
		params = append(params, p)
	}
	return params, nil
}

// LoadParameters returns the parameter values by name (without limits).
func LoadParameters(scriptPath string) (map[string]any, error) {
	params, err := ReadParameters(scriptPath)
	if err != nil {
		return nil, err
	}
	values := map[string]any{}
	for _, p := range params {
		values[p.Name] = p.Value
	}
	return values, nil
}

// WriteParameters saves the parameters (values and limits) in the given
// order, indented, as the files are written by hand.
func WriteParameters(scriptPath string, params []Parameter) error {
	var b bytes.Buffer
	b.WriteString("{\n")
	first := true
	field := func(key string, value any) error {
		data, err := json.Marshal(value)
		if err != nil {
			return err
		}
		if !first {
			b.WriteString(",\n")
		}
		first = false
		name, _ := json.Marshal(key)
		fmt.Fprintf(&b, "    %s: %s", name, data)
		return nil
	}
	for _, p := range params {
		if err := field(p.Name, p.Value); err != nil {
			return err
		}
		if p.Min != nil {
			_ = field(p.Name+"_min", *p.Min)
		}
		if p.Max != nil {
			_ = field(p.Name+"_max", *p.Max)
		}
	}
	b.WriteString("\n}\n")
	return os.WriteFile(ParametersFile(scriptPath), b.Bytes(), 0o644)
}

// Check validates a new value for p (it may come as text from the page)
// and returns it with the type of the current value.
func (p Parameter) Check(value any) (any, error) {
	switch p.Value.(type) {
	case bool:
		if b, ok := value.(bool); ok {
			return b, nil
		}
		return nil, fmt.Errorf("%s must be true or false", p.Name)
	case float64:
		n, ok := toNumber(value)
		if !ok {
			return nil, fmt.Errorf("%s must be a number", p.Name)
		}
		if p.wholeNumbers() && n != math.Trunc(n) {
			return nil, fmt.Errorf("%s must be a whole number", p.Name)
		}
		if p.Min != nil && n < *p.Min || p.Max != nil && n > *p.Max {
			return nil, fmt.Errorf("%s must be between %s and %s", p.Name, num(p.Min), num(p.Max))
		}
		return n, nil
	case string:
		if s, ok := value.(string); ok {
			return s, nil
		}
		return nil, fmt.Errorf("%s must be text", p.Name)
	}
	return nil, fmt.Errorf("%s cannot be changed", p.Name)
}

// wholeNumbers tells whether the value and its limits are whole numbers
// (then the page shows steps of 1 and only whole numbers are accepted).
func (p Parameter) wholeNumbers() bool {
	for _, x := range []*float64{p.Min, p.Max} {
		if x != nil && *x != math.Trunc(*x) {
			return false
		}
	}
	v, _ := p.Value.(float64)
	return v == math.Trunc(v)
}

// Step is the slider step for a number parameter.
func (p Parameter) Step() float64 {
	if p.wholeNumbers() || p.Min == nil || p.Max == nil {
		return 1
	}
	return (*p.Max - *p.Min) / 100
}

func num(x *float64) string {
	if x == nil {
		return "?"
	}
	return strconv.FormatFloat(*x, 'f', -1, 64)
}

func toNumber(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return f, err == nil
	}
	return 0, false
}

// orderedObject decodes a JSON object keeping the order of its keys.
func orderedObject(data []byte) ([]string, map[string]any, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return nil, nil, errors.New("expected a JSON object")
	}
	var keys []string
	values := map[string]any{}
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, nil, err
		}
		key := tok.(string)
		var value any
		if err := dec.Decode(&value); err != nil {
			return nil, nil, err
		}
		if _, seen := values[key]; !seen {
			keys = append(keys, key)
		}
		values[key] = value
	}
	return keys, values, nil
}
