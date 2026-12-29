package operations

import "reflect"

// schemaOf writes the JSON Schema of a type.
func schemaOf(t reflect.Type) map[string]any {
	t = indirect(t)
	switch s := shapeOf(t); s {
	case anyShape:
		return map[string]any{}
	case arrayShape:
		return map[string]any{"type": "array", "items": schemaOf(t.Elem())}
	case mapShape:
		return map[string]any{"type": "object", "additionalProperties": schemaOf(t.Elem())}
	case structShape:
		return objectSchema(t)
	default:
		return map[string]any{"type": string(s)}
	}
}

func objectSchema(t reflect.Type) map[string]any {
	properties := map[string]any{}
	required := []string{}
	for _, f := range fieldsOf(t) {
		properties[f.name] = propertySchema(f)
		if f.required {
			required = append(required, f.name)
		}
	}
	schema := map[string]any{"type": "object", "properties": properties, "additionalProperties": false}
	if len(required) > 0 {
		schema["required"] = required
	}
	return schema
}

func propertySchema(f field) map[string]any {
	schema := schemaOf(f.typ)
	if f.doc != "" {
		schema["description"] = f.doc
	}
	if len(f.enum) == 0 {
		return schema
	}
	// The choices of a list are those of its items.
	target := schema
	if items, ok := schema["items"].(map[string]any); ok {
		target = items
	}
	target["enum"] = f.enum
	return schema
}
