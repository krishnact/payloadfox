// Package routing resolves which routes match an event and evaluates
// filter conditions against the payload (PRD §5.8, TDD §6).
package routing

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// Condition is one predicate, or a combinator {"all"|"any"|"not"}.
type Condition map[string]any

// Evaluate reports whether doc satisfies cond. Path fields use dot notation
// (e.g. "data.transaction_status", "event_type") against the merged doc.
func Evaluate(cond Condition, doc map[string]any) bool {
	if all, ok := cond["all"].([]any); ok {
		for _, c := range all {
			m, ok := c.(map[string]any)
			if !ok || !Evaluate(m, doc) {
				return false
			}
		}
		return true
	}
	if list, ok := cond["any"].([]any); ok {
		for _, c := range list {
			if m, ok := c.(map[string]any); ok && Evaluate(m, doc) {
				return true
			}
		}
		return false
	}
	if not, ok := cond["not"].(map[string]any); ok {
		return !Evaluate(not, doc)
	}
	field, _ := cond["field"].(string)
	op, _ := cond["operator"].(string)
	want := cond["value"]
	got, present := lookup(doc, field)
	switch op {
	case "exists":
		return present
	case "not_exists":
		return !present
	}
	if !present {
		return false
	}
	switch op {
	case "equals":
		return eq(got, want)
	case "not_equals":
		return !eq(got, want)
	case "gt", "gte", "lt", "lte":
		return cmpNum(got, want, op)
	case "contains":
		s, ok1 := toStr(got)
		sub, ok2 := toStr(want)
		return ok1 && ok2 && strings.Contains(s, sub)
	case "starts_with":
		s, ok1 := toStr(got)
		sub, ok2 := toStr(want)
		return ok1 && ok2 && strings.HasPrefix(s, sub)
	case "ends_with":
		s, ok1 := toStr(got)
		sub, ok2 := toStr(want)
		return ok1 && ok2 && strings.HasSuffix(s, sub)
	case "in":
		list, ok := want.([]any)
		if !ok {
			return false
		}
		for _, v := range list {
			if eq(got, v) {
				return true
			}
		}
		return false
	case "regex":
		pat, ok := toStr(want)
		if !ok {
			return false
		}
		re, err := regexp.Compile(pat)
		if err != nil {
			return false
		}
		s, ok := toStr(got)
		return ok && re.MatchString(s)
	}
	return false
}

// MatchAll reports whether every condition in list holds (empty list matches).
func MatchAll(list []Condition, raw json.RawMessage, eventType, subject, source string) bool {
	var data any
	_ = json.Unmarshal(raw, &data)
	doc := map[string]any{
		"event_type": eventType,
		"subject":    subject,
		"source":     source,
		"data":       data,
	}
	for _, c := range list {
		if !Evaluate(c, doc) {
			return false
		}
	}
	return true
}

func lookup(doc map[string]any, path string) (any, bool) {
	if path == "" {
		return nil, false
	}
	var cur any = doc
	for _, p := range strings.Split(path, ".") {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		cur, ok = m[p]
		if !ok {
			return nil, false
		}
	}
	return cur, true
}

func toStr(v any) (string, bool) {
	switch t := v.(type) {
	case string:
		return t, true
	case json.Number:
		return t.String(), true
	case float64:
		return fmt.Sprintf("%v", t), true
	case bool:
		return fmt.Sprintf("%v", t), true
	}
	return "", false
}

func toNum(v any) (float64, bool) {
	switch t := v.(type) {
	case float64:
		return t, true
	case json.Number:
		f, err := t.Float64()
		return f, err == nil
	case string:
		var f float64
		_, err := fmt.Sscanf(t, "%g", &f)
		return f, err == nil
	}
	return 0, false
}

func eq(a, b any) bool {
	if as, ok := toStr(a); ok {
		if bs, ok := toStr(b); ok {
			// Prefer numeric comparison when both sides parse as numbers.
			if af, ok1 := toNum(a); ok1 {
				if bf, ok2 := toNum(b); ok2 {
					return af == bf
				}
			}
			return as == bs
		}
	}
	return false
}

func cmpNum(a, b any, op string) bool {
	af, ok1 := toNum(a)
	bf, ok2 := toNum(b)
	if !ok1 || !ok2 {
		return false
	}
	switch op {
	case "gt":
		return af > bf
	case "gte":
		return af >= bf
	case "lt":
		return af < bf
	case "lte":
		return af <= bf
	}
	return false
}
