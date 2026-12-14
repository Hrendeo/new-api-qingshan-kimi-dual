package openai

import (
	"bytes"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
)

// Only inspect constraints relevant to mandatory recursion. The raw schema
// stays intact, including the caller's ordering of function parameters.
type kimiToolSchema struct {
	Ref        string                     `json:"$ref"`
	Defs       map[string]*kimiToolSchema `json:"$defs"`
	Type       any                        `json:"type"`
	Properties map[string]*kimiToolSchema `json:"properties"`
	Required   []string                   `json:"required"`
	Items      *kimiToolSchema            `json:"items"`
	MinItems   int                        `json:"minItems"`
	AnyOf      []*kimiToolSchema          `json:"anyOf"`
	OneOf      []*kimiToolSchema          `json:"oneOf"`
	AllOf      []*kimiToolSchema          `json:"allOf"`
}

// The strict Kimi tool decoder cannot construct a finite argument if every
// path through a recursion requires another object or non-empty array.
func kimiToolSchemaLoops(fn dto.FunctionRequest) bool {
	if fn.Strict != nil && !*fn.Strict || !bytes.Contains(fn.Parameters, []byte(`"$ref"`)) {
		return false
	}
	var root kimiToolSchema
	if common.Unmarshal(fn.Parameters, &root) != nil {
		return false
	}
	// Only resolve document-local pointers. Leave unsupported constructs and
	// oversized traversal graphs to the provider's full schema validator.
	refs := map[string]*kimiToolSchema{"#": &root}
	escape := strings.NewReplacer("~", "~0", "/", "~1")
	for name, schema := range root.Defs {
		refs["#/$defs/"+escape.Replace(name)] = schema
	}
	active := make(map[*kimiToolSchema]int)
	budget := 32768
	var loops func(*kimiToolSchema, int) bool
	loops = func(s *kimiToolSchema, optional int) bool {
		if s == nil || budget <= 0 || len(active) >= 256 {
			return false
		}
		budget--
		if before, ok := active[s]; ok {
			// A cycle can stop at an optional property or an empty array.
			// An optional edge *leading into* a mandatory cycle cannot end it.
			return before == optional
		}
		active[s] = optional
		defer delete(active, s)
		if loops(refs[s.Ref], optional) {
			return true
		}
		for _, branch := range s.AllOf {
			if loops(branch, optional) {
				return true
			}
		}
		for _, choices := range [][]*kimiToolSchema{s.AnyOf, s.OneOf} {
			allLoop := len(choices) > 0
			for _, branch := range choices {
				if !loops(branch, optional) {
					allLoop = false
					break
				}
			}
			if allLoop {
				return true
			}
		}
		// MFJS infers an omitted object/array type from its structural keywords.
		// Leave explicit unions to the provider, since they can admit null.
		if len(s.Properties) > 0 && (s.Type == nil || s.Type == "object") {
			required := make(map[string]bool, len(s.Required))
			for _, name := range s.Required {
				required[name] = true
			}
			for name, property := range s.Properties {
				step := optional
				if !required[name] {
					step++
				}
				if loops(property, step) {
					return true
				}
			}
		}
		if s.Items != nil && (s.Type == nil || s.Type == "array") {
			if s.MinItems <= 0 {
				optional++
			}
			return loops(s.Items, optional)
		}
		return false
	}
	return loops(&root, 0)
}
