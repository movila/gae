// Package yamlcheck checks YAML against Go configuration types without applying
// the scalar coercions used by the runtime decoder.
package yamlcheck

import (
	"fmt"
	"reflect"
	"strings"

	"gopkg.in/yaml.v3"
)

// Shape checks declared fields and types, reporting errors at their YAML paths.
// A yaml.Node field is a boundary owned by its caller's separate validator.
func Shape(node *yaml.Node, shape reflect.Type, path string) error {
	return check(node, shape, path, make(map[*yaml.Node]bool))
}

func check(node *yaml.Node, shape reflect.Type, path string, active map[*yaml.Node]bool) error {
	if shape == reflect.TypeFor[yaml.Node]() {
		return nil
	}
	if node.Kind == yaml.AliasNode {
		if node.Alias == nil || active[node.Alias] {
			return fmt.Errorf("%s: invalid or recursive YAML alias", path)
		}
		active[node.Alias] = true
		defer delete(active, node.Alias)
		return check(node.Alias, shape, path, active)
	}
	// Explicit null has historically left ordinary settings at their defaults.
	if node.ShortTag() == "!!null" {
		return nil
	}
	switch shape.Kind() {
	case reflect.Struct:
		if node.Kind != yaml.MappingNode {
			return expected(path, node, "a mapping")
		}
		return mapping(node, shape, path, active)
	case reflect.Slice:
		if node.Kind != yaml.SequenceNode {
			return expected(path, node, "a sequence")
		}
		for i, value := range node.Content {
			if err := check(value, shape.Elem(), fmt.Sprintf("%s[%d]", path, i), active); err != nil {
				return err
			}
		}
	case reflect.String:
		if node.Kind != yaml.ScalarNode || node.ShortTag() != "!!str" {
			return expected(path, node, "a string")
		}
	case reflect.Bool:
		// Keep YAML v3's compatibility with legacy boolean spellings.
		var value bool
		if node.Kind != yaml.ScalarNode || node.Decode(&value) != nil {
			return expected(path, node, "a boolean")
		}
	case reflect.Int:
		var value int
		if node.Kind != yaml.ScalarNode || node.ShortTag() != "!!int" || node.Decode(&value) != nil {
			return expected(path, node, "an integer")
		}
	default:
		return fmt.Errorf("%s: unsupported configuration field type %s", path, shape)
	}
	return nil
}

func mapping(node *yaml.Node, shape reflect.Type, path string, active map[*yaml.Node]bool) error {
	fields := make(map[string]reflect.Type, shape.NumField())
	for i := 0; i < shape.NumField(); i++ {
		field := shape.Field(i)
		name, _, _ := strings.Cut(field.Tag.Get("yaml"), ",")
		fields[name] = field.Type
	}
	seen := make(map[string]bool, len(node.Content)/2)
	for i := 0; i < len(node.Content); i += 2 {
		key, value := node.Content[i], node.Content[i+1]
		if key.Kind != yaml.ScalarNode || (key.ShortTag() != "!!str" && key.ShortTag() != "!!merge") {
			return expected(path, key, "a string key")
		}
		child := key.Value
		if path != "" {
			child = path + "." + child
		}
		if seen[key.Value] {
			return fmt.Errorf("%s: duplicate key (line %d)", child, key.Line)
		}
		seen[key.Value] = true
		if key.ShortTag() == "!!merge" {
			if err := merge(value, shape, path, active); err != nil {
				return err
			}
			continue
		}
		field, ok := fields[key.Value]
		if !ok {
			return fmt.Errorf("%s: unknown key (line %d)", child, key.Line)
		}
		if err := check(value, field, child, active); err != nil {
			return err
		}
	}
	return nil
}

func merge(node *yaml.Node, shape reflect.Type, path string, active map[*yaml.Node]bool) error {
	if node.Kind != yaml.SequenceNode {
		return check(node, shape, path, active)
	}
	for _, item := range node.Content {
		if err := check(item, shape, path, active); err != nil {
			return err
		}
	}
	return nil
}

func expected(path string, node *yaml.Node, want string) error {
	if path == "" {
		path = "document root"
	}
	return fmt.Errorf("%s: expected %s (line %d)", path, want, node.Line)
}
