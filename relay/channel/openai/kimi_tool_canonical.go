package openai

import (
	"bytes"
	"slices"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/tidwall/gjson"
)

// CanonicalizeKimiStrictTools is called on the outbound Nexaxis Chat copy,
// after resolving message-level tool declarations. Never mutate retry data.
func CanonicalizeKimiStrictTools(req *dto.GeneralOpenAIRequest) *dto.GeneralOpenAIRequest {
	out := req
	for i, t := range req.Tools {
		f := t.Function
		if t.Type != "function" || f.Strict == nil || !*f.Strict || len(f.Parameters) == 0 || len(f.Parameters) > 1<<20 {
			continue
		}
		if !bytes.Contains(f.Parameters, []byte(`"required"`)) && !bytes.Contains(f.Parameters, []byte(`"enum"`)) && !bytes.Contains(f.Parameters, []byte(`"anyOf"`)) {
			continue
		}
		root := gjson.ParseBytes(f.Parameters)
		c := kimiSchemaCanon{defs: root.Get("$defs").Map(), budget: 32768}
		raw := c.normalize(root, 0, nil)
		if raw == root.Raw || c.budget <= 0 || len(raw) > 1<<20 {
			continue
		}
		if out == req {
			copy := *req
			copy.Tools = slices.Clone(req.Tools)
			out = &copy
		}
		out.Tools[i].Function.Parameters = []byte(raw)
	}
	return out
}

type kimiSchemaCanon struct {
	defs   map[string]gjson.Result
	budget int
}

// Rebuild changed containers from raw tokens to keep property order, escaped
// keys and numeric lexemes. Passing schemas are returned byte-for-byte.
func kimiSchemaObject(obj gjson.Result, replace map[string]string) string {
	if len(replace) == 0 {
		return obj.Raw
	}
	parts := make([]string, 0, len(replace))
	obj.ForEach(func(k, v gjson.Result) bool {
		value := v.Raw
		if updated, ok := replace[k.Str]; ok {
			value = updated
			delete(replace, k.Str)
		}
		if value != "" {
			parts = append(parts, k.Raw+":"+value)
		}
		return true
	})
	for _, name := range []string{"type", "minLength", "maxLength"} {
		if v := replace[name]; v != "" {
			parts = append(parts, strconv.Quote(name)+":"+v)
		}
	}
	return "{" + strings.Join(parts, ",") + "}"
}

func (c *kimiSchemaCanon) normalize(s gjson.Result, depth int, inherited map[string]gjson.Result) string {
	if !s.IsObject() || c.budget <= 0 {
		return s.Raw
	}
	if depth >= 64 {
		c.budget = 0
		return s.Raw
	}
	c.budget--
	fields := s.Map()
	patches := map[string]string{}
	for _, name := range []string{"type", "minLength", "maxLength"} {
		p, v := inherited[name], fields[name]
		if !p.Exists() {
			continue
		}
		if !v.Exists() || name == "minLength" && p.Int() > v.Int() || name == "maxLength" && p.Int() < v.Int() {
			fields[name] = p
			patches[name] = p.Raw
		}
	}
	typ := fields["type"]
	if required := fields["required"]; required.IsArray() {
		props := fields["properties"].Map()
		kept := []string{}
		names := required.Array()
		for _, v := range names {
			if _, ok := props[v.Str]; ok && v.Type == gjson.String {
				kept = append(kept, v.Raw)
			}
		}
		if len(kept) == 0 {
			patches["required"] = ""
		} else if len(kept) != len(names) {
			patches["required"] = "[" + strings.Join(kept, ",") + "]"
		}
	}
	if enums := fields["enum"]; enums.IsArray() && typ.Exists() {
		kept := []string{}
		values := enums.Array()
		for _, v := range values {
			if kimiEnumMatches(typ, v) {
				kept = append(kept, v.Raw)
			}
		}
		if len(kept) == 0 {
			patches["enum"] = ""
		} else if len(kept) != len(values) {
			patches["enum"] = "[" + strings.Join(kept, ",") + "]"
		}
	}
	for _, name := range []string{"properties", "$defs", "definitions", "patternProperties"} {
		obj := fields[name]
		if !obj.IsObject() {
			continue
		}
		changes := map[string]string{}
		obj.ForEach(func(key, v gjson.Result) bool {
			if updated := c.normalize(v, depth+1, nil); updated != v.Raw {
				changes[key.Str] = updated
			}
			return c.budget > 0
		})
		if len(changes) > 0 {
			patches[name] = kimiSchemaObject(obj, changes)
		}
	}
	for _, name := range []string{"items", "additionalProperties", "contains"} {
		v := fields[name]
		if updated := c.normalize(v, depth+1, nil); updated != v.Raw {
			patches[name] = updated
		}
	}
	for _, name := range []string{"anyOf", "oneOf", "allOf", "prefixItems"} {
		list := fields[name]
		if !list.IsArray() {
			continue
		}
		var parent map[string]gjson.Result
		if name == "anyOf" {
			parent = fields
		}
		var keep []string
		changed := false
		for _, v := range list.Array() {
			if parent != nil && typ.Type == gjson.String && v.IsObject() {
				bt := v.Get("type")
				if ref, ok := strings.CutPrefix(v.Get("$ref").Str, "#/$defs/"); ok && !bt.Exists() {
					bt = c.defs[ref].Get("type")
				}
				if bt.Type == gjson.String && bt.Str != typ.Str && !(bt.Str == "integer" && typ.Str == "number" || bt.Str == "number" && typ.Str == "integer") {
					changed = true
					continue
				}
			}
			raw := c.normalize(v, depth+1, parent)
			changed = changed || raw != v.Raw
			keep = append(keep, raw)
		}
		if !changed {
			continue
		}
		if len(keep) == 0 {
			patches[name] = ""
			delete(patches, "type")
			if s.Get("type").Exists() {
				patches["type"] = ""
			}
		} else {
			patches[name] = "[" + strings.Join(keep, ",") + "]"
		}
	}
	return kimiSchemaObject(s, patches)
}

func kimiEnumMatches(t, v gjson.Result) bool {
	if t.IsArray() {
		for _, choice := range t.Array() {
			if kimiEnumMatches(choice, v) {
				return true
			}
		}
		return false
	}
	switch t.Str {
	case "object":
		return v.IsObject()
	case "array":
		return v.IsArray()
	case "boolean":
		return v.Type == gjson.True || v.Type == gjson.False
	case "null":
		return v.Type == gjson.Null
	case "number":
		return v.Type == gjson.Number
	case "integer":
		return v.Type == gjson.Number && (!strings.ContainsAny(v.Raw, ".eE") || v.Float() == float64(v.Int()))
	case "string":
		return v.Type == gjson.String
	}
	return true
}
