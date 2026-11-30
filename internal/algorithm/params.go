package algorithm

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

// Parameter of an algorithm, from params.json in its folder. Every
// parameter is an object with its value and, for numbers, optional limits:
//
//	{
//	    "cycle": {"value": true},
//	    "deep": {"value": 7, "min": 1, "max": 20}
//	}
//
// Values are bool, float64 (JSON numbers) or string. A number with limits
// is shown as a slider in the interface.
type Parameter struct {
	Name     string
	Value    any
	Min, Max *float64 // both set or both nil; only for numbers
}

// ParametersFile returns the params.json of the algorithm in dir.
func ParametersFile(dir string) string {
	return filepath.Join(dir, ParamsFile)
}

// ReadParameters reads the parameters of the algorithm in dir, in file
// order. An algorithm without params.json has no parameters.
func ReadParameters(dir string) ([]Parameter, error) {
	data, err := os.ReadFile(ParametersFile(dir))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	keys, values, err := orderedObject(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", ParametersFile(dir), err)
	}
	var params []Parameter
	for _, key := range keys {
		p, err := parseParameter(key, values[key])
		if err != nil {
			return nil, fmt.Errorf("%s: %w", ParametersFile(dir), err)
		}
		params = append(params, p)
	}
	return params, nil
}

// parseParameter reads {"value": ..., "min": ..., "max": ...}.
func parseParameter(name string, raw any) (Parameter, error) {
	p := Parameter{Name: name}
	obj, ok := raw.(map[string]any)
	if !ok {
		example, _ := json.Marshal(map[string]any{"value": raw})
		return p, fmt.Errorf("parameter %q must be an object, like %s", name, example)
	}
	for key := range obj {
		if key != "value" && key != "min" && key != "max" {
			return p, fmt.Errorf("parameter %q: unknown field %q (use value, min, max)", name, key)
		}
	}
	p.Value, ok = obj["value"]
	switch p.Value.(type) {
	case bool, float64, string:
	default:
		if !ok {
			return p, fmt.Errorf("parameter %q has no \"value\"", name)
		}
		return p, fmt.Errorf("parameter %q: the value must be true/false, a number or text", name)
	}
	lo, hasMin := obj["min"]
	hi, hasMax := obj["max"]
	if !hasMin && !hasMax {
		return p, nil
	}
	value, isNumber := p.Value.(float64)
	min, minOK := lo.(float64)
	max, maxOK := hi.(float64)
	switch {
	case !isNumber:
		return p, fmt.Errorf("parameter %q: min and max are only for numbers", name)
	case hasMin != hasMax:
		return p, fmt.Errorf("parameter %q: give both min and max", name)
	case !minOK || !maxOK:
		return p, fmt.Errorf("parameter %q: min and max must be numbers", name)
	case min > max:
		return p, fmt.Errorf("parameter %q: min is greater than max", name)
	case value < min || value > max:
		return p, fmt.Errorf("parameter %q: the value %s is outside %s..%s", name, num(&value), num(&min), num(&max))
	}
	p.Min, p.Max = &min, &max
	return p, nil
}

// LoadParameters returns the parameter values by name (without limits).
func LoadParameters(dir string) (map[string]any, error) {
	params, err := ReadParameters(dir)
	if err != nil {
		return nil, err
	}
	values := map[string]any{}
	for _, p := range params {
		values[p.Name] = p.Value
	}
	return values, nil
}

// WriteParameters saves the parameters in the given order, one per line,
// in the same format people write by hand.
func WriteParameters(dir string, params []Parameter) error {
	var b bytes.Buffer
	b.WriteString("{\n")
	for i, p := range params {
		name, _ := json.Marshal(p.Name)
		value, err := json.Marshal(p.Value)
		if err != nil {
			return err
		}
		fmt.Fprintf(&b, "    %s: {\"value\": %s", name, value)
		if p.Min != nil && p.Max != nil {
			fmt.Fprintf(&b, ", \"min\": %s, \"max\": %s", num(p.Min), num(p.Max))
		}
		b.WriteString("}")
		if i < len(params)-1 {
			b.WriteString(",")
		}
		b.WriteString("\n")
	}
	b.WriteString("}\n")
	return os.WriteFile(ParametersFile(dir), b.Bytes(), 0o644)
}

// ValueError is a value refused by Check. Want says what was expected:
// bool, number, whole, range (between Min and Max), text or fixed (the
// parameter cannot be changed).
type ValueError struct {
	Name, Want, Min, Max string
}

func (e *ValueError) Error() string {
	switch e.Want {
	case "bool":
		return e.Name + " must be true or false"
	case "number":
		return e.Name + " must be a number"
	case "whole":
		return e.Name + " must be a whole number"
	case "range":
		return fmt.Sprintf("%s must be between %s and %s", e.Name, e.Min, e.Max)
	case "text":
		return e.Name + " must be text"
	}
	return e.Name + " cannot be changed"
}

// Check validates a new value for p (it may come as text from the page)
// and returns it with the type of the current value.
func (p Parameter) Check(value any) (any, error) {
	refuse := func(want string) (any, error) {
		return nil, &ValueError{Name: p.Name, Want: want, Min: num(p.Min), Max: num(p.Max)}
	}
	switch p.Value.(type) {
	case bool:
		if b, ok := value.(bool); ok {
			return b, nil
		}
		return refuse("bool")
	case float64:
		n, ok := toNumber(value)
		if !ok {
			return refuse("number")
		}
		if p.wholeNumbers() && n != math.Trunc(n) {
			return refuse("whole")
		}
		if p.Min != nil && n < *p.Min || p.Max != nil && n > *p.Max {
			return refuse("range")
		}
		return n, nil
	case string:
		if s, ok := value.(string); ok {
			return s, nil
		}
		return refuse("text")
	}
	return refuse("fixed")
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
