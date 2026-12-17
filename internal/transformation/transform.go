// Package transformation reshapes event payloads per destination before send
// (PRD §5.11). Ops run in order against a copy of the raw payload; paths use
// dot notation relative to the payload root ("data." prefix is accepted and
// stripped, matching routing examples). String values support {{path}}
// interpolation from the source document.
package transformation

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Op is one transformation step, decoded from transform_config.
type Op struct {
	Op      string         `json:"op"`
	Field   string         `json:"field"`
	From    string         `json:"from"`
	To      string         `json:"to"`
	Value   any            `json:"value"`
	Mapping map[string]any `json:"mapping"`
	Default any            `json:"default"`
	Fields  []string       `json:"fields"`
	Name    string         `json:"name"`
}

// Headers is the header-mapping subset of a transform run.
type Headers map[string]string

var interp = regexp.MustCompile(`\{\{\s*([a-zA-Z0-9_.]+)\s*\}\}`)

// Apply runs ops against raw and returns the transformed document plus any
// header mappings. Unknown ops and unresolvable required paths are errors
// (caller records a permanent delivery failure, never sends half-shaped data).
func Apply(raw []byte, ops []Op) (out []byte, hdrs Headers, err error) {
	var doc any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, nil, fmt.Errorf("invalid payload: %w", err)
	}
	m, ok := doc.(map[string]any)
	if !ok {
		return nil, nil, fmt.Errorf("payload must be a JSON object")
	}
	hdrs = Headers{}
	for i, op := range ops {
		if err := applyOne(m, op, hdrs); err != nil {
			return nil, nil, fmt.Errorf("op %d (%s): %w", i, op.Op, err)
		}
	}
	out, err = json.Marshal(m)
	if err != nil {
		return nil, nil, err
	}
	return out, hdrs, nil
}

func applyOne(doc map[string]any, op Op, hdrs Headers) error {
	switch op.Op {
	case "rename":
		v, ok := take(doc, op.From)
		if !ok {
			return fmt.Errorf("missing field %q", op.From)
		}
		setPath(doc, op.To, v)
	case "remove":
		take(doc, op.Field)
	case "set":
		v, err := resolveValue(op.Value, doc)
		if err != nil {
			return err
		}
		setPath(doc, op.Field, v)
	case "convert":
		v, ok := lookup(doc, op.Field)
		if !ok {
			return fmt.Errorf("missing field %q", op.Field)
		}
		c, err := convert(v, op.To)
		if err != nil {
			return fmt.Errorf("field %q: %w", op.Field, err)
		}
		setPath(doc, op.Field, c)
	case "map":
		v, _ := lookup(doc, op.Field)
		key := fmt.Sprintf("%v", v)
		if nv, ok := op.Mapping[key]; ok {
			setPath(doc, op.Field, nv)
		} else if op.Default != nil {
			setPath(doc, op.Field, op.Default)
		}
	case "extract":
		v, ok := lookup(doc, op.From)
		if !ok {
			return fmt.Errorf("missing field %q", op.From)
		}
		setPath(doc, op.To, v)
	case "merge":
		merged := map[string]any{}
		for _, f := range op.Fields {
			v, ok := lookup(doc, f)
			if !ok {
				return fmt.Errorf("missing field %q", f)
			}
			sub, ok := v.(map[string]any)
			if !ok {
				return fmt.Errorf("field %q is not an object", f)
			}
			for k, val := range sub {
				merged[k] = val
			}
		}
		setPath(doc, op.To, merged)
	case "redact":
		if _, ok := lookup(doc, op.Field); !ok {
			return fmt.Errorf("missing field %q", op.Field)
		}
		setPath(doc, op.Field, "***")
	case "header":
		if op.Name == "" {
			return fmt.Errorf("header op needs a name")
		}
		v, err := resolveValue(op.Value, doc)
		if err != nil {
			return err
		}
		s, ok := v.(string)
		if !ok {
			s = fmt.Sprintf("%v", v)
		}
		hdrs[op.Name] = s
	default:
		return fmt.Errorf("unknown op %q", op.Op)
	}
	return nil
}

// normalize strips an optional leading "data." so routing-style paths work.
func normalize(p string) string {
	return strings.TrimPrefix(p, "data.")
}

func lookup(doc map[string]any, path string) (any, bool) {
	path = normalize(path)
	if path == "" {
		return nil, false
	}
	var cur any = doc
	for _, part := range strings.Split(path, ".") {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		cur, ok = m[part]
		if !ok {
			return nil, false
		}
	}
	return cur, true
}

// take removes the leaf and returns its value.
func take(doc map[string]any, path string) (any, bool) {
	path = normalize(path)
	parts := strings.Split(path, ".")
	if len(parts) == 0 || parts[0] == "" {
		return nil, false
	}
	cur := doc
	for _, part := range parts[:len(parts)-1] {
		next, ok := cur[part].(map[string]any)
		if !ok {
			return nil, false
		}
		cur = next
	}
	v, ok := cur[parts[len(parts)-1]]
	if ok {
		delete(cur, parts[len(parts)-1])
	}
	return v, ok
}

func setPath(doc map[string]any, path string, v any) {
	path = normalize(path)
	parts := strings.Split(path, ".")
	cur := doc
	for _, part := range parts[:len(parts)-1] {
		next, ok := cur[part].(map[string]any)
		if !ok {
			next = map[string]any{}
			cur[part] = next
		}
		cur = next
	}
	cur[parts[len(parts)-1]] = v
}

// resolveValue interpolates {{path}} templates inside strings; other values
// pass through unchanged.
func resolveValue(v any, doc map[string]any) (any, error) {
	s, ok := v.(string)
	if !ok {
		return v, nil
	}
	var sb strings.Builder
	rest := s
	for {
		loc := interp.FindStringSubmatchIndex(rest)
		if loc == nil {
			sb.WriteString(rest)
			break
		}
		sb.WriteString(rest[:loc[0]])
		val, ok := lookup(doc, rest[loc[2]:loc[3]])
		if !ok {
			return nil, fmt.Errorf("unresolvable {{%s}}", rest[loc[2]:loc[3]])
		}
		if str, ok := val.(string); ok {
			sb.WriteString(str)
		} else {
			sb.WriteString(fmt.Sprintf("%v", val))
		}
		rest = rest[loc[1]:]
	}
	return sb.String(), nil
}

func convert(v any, to string) (any, error) {
	switch to {
	case "string":
		if s, ok := v.(string); ok {
			return s, nil
		}
		return fmt.Sprintf("%v", v), nil
	case "number":
		switch t := v.(type) {
		case float64:
			return t, nil
		case string:
			f, err := strconv.ParseFloat(strings.TrimSpace(t), 64)
			if err != nil {
				return nil, fmt.Errorf("cannot convert %q to number", t)
			}
			return f, nil
		case bool:
			if t {
				return float64(1), nil
			}
			return float64(0), nil
		default:
			return nil, fmt.Errorf("cannot convert %T to number", v)
		}
	case "boolean":
		switch t := v.(type) {
		case bool:
			return t, nil
		case string:
			b, err := strconv.ParseBool(strings.TrimSpace(t))
			if err != nil {
				return nil, fmt.Errorf("cannot convert %q to boolean", t)
			}
			return b, nil
		case float64:
			return t != 0, nil
		default:
			return nil, fmt.Errorf("cannot convert %T to boolean", v)
		}
	default:
		return nil, fmt.Errorf("unknown conversion %q", to)
	}
}
