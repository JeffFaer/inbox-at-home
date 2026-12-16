package yaml

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"

	yaml "go.yaml.in/yaml/v3"
)

// Decode a type while also capturing the raw, original YAML.
func Decode(r io.Reader, raw *yaml.Node, t any) error {
	if err := yaml.NewDecoder(r).Decode(raw); err != nil {
		if errors.Is(err, io.EOF) {
			return nil
		}
		return fmt.Errorf("decoding raw: %w", err)
	}
	if err := raw.Decode(t); err != nil {
		return fmt.Errorf("decoding %T: %w", t, err)
	}
	return nil
}

// Update creates an updated *yaml.Node tree that should be persisted back to disk.
// original is the raw document that was read from disk.
// current is the current value of the config.
// defaults are the defaults that were applied on top of original when it was read.
//
// The resulting *yaml.Node will only be present if there are changes that need
// to be persisted.
// The resulting *yaml.Node tree will contain all values that aren't defaults,
// but it will include defaults if they were explicitly set in the original.
func Update[T any](original *yaml.Node, current, defaults T) (*yaml.Node, error) {
	cur := new(yaml.Node)
	def := new(yaml.Node)

	if err := cur.Encode(current); err != nil {
		return nil, fmt.Errorf("encoding current: %w", err)
	}
	if err := def.Encode(defaults); err != nil {
		return nil, fmt.Errorf("encoding defaults: %w", err)
	}

	return updateYAML("", original, cur, def)
}

func updateYAML(path string, original, current, defaults *yaml.Node) (*yaml.Node, error) {
	if current == nil && defaults == nil {
		return nil, nil
	}
	kind := func(n *yaml.Node) yaml.Kind {
		if n == nil {
			return 0
		}
		return n.Kind
	}
	switch kind := coalesceFunc(kind, original, current, defaults); kind {
	case yaml.DocumentNode:
		return updateYAML(path, unwrapDocument(original), unwrapDocument(current), unwrapDocument(defaults))
	case yaml.MappingNode:
		curByName := unwrapMapping(current)
		defByName := unwrapMapping(defaults)
		handled := make(map[string]bool)

		var copied bool
		ret := sync.OnceValue(func() *yaml.Node {
			copied = true
			var ret *yaml.Node
			if original == nil {
				ret = new(yaml.Node)
			} else {
				copy := *original
				ret = &copy
			}
			ret.Kind = kind
			ret.Content = slices.Clone(ret.Content)
			return ret
		})

		for i := 0; i < len(original.Content); i += 2 {
			k := original.Content[i].Value
			v := original.Content[i+1]
			handled[k] = true
			path := strings.Join([]string{path, k}, ".")

			n, err := updateYAML(path, v, curByName[k], defByName[k])
			if err != nil {
				return nil, fmt.Errorf("%s: %w", path, err)
			}
			if n != nil {
				ret().Content[i+1] = n
			}
		}

		for i := 0; i < len(current.Content); i += 2 {
			k := current.Content[i].Value
			v := current.Content[i+1]
			if handled[k] {
				continue
			}
			handled[k] = true
			path := strings.Join([]string{path, k}, ".")

			n, err := updateYAML(path, nil, v, defByName[k])
			if err != nil {
				return nil, fmt.Errorf("%s: %w", path, err)
			}
			if n != nil {
				ret().Content = append(ret().Content, current.Content[i], v)
			}
		}

		if copied {
			return ret(), nil
		}
		return nil, nil
	case yaml.ScalarNode:
		orig, cur, def := unwrapScalar(original), unwrapScalar(current), unwrapScalar(defaults)

		ret := sync.OnceValue(func() *yaml.Node {
			if original == nil {
				return current
			}
			copy := *original
			copy.Value = current.Value
			return &copy
		})

		if orig != nil && (cur == nil || *orig != *cur) {
			// orig != nil -> value was set in the original config
			// value isn't the same -> we need to update the config
			return ret(), nil
		}
		if orig == nil && (cur != nil && (def == nil || *cur != *def)) {
			// orig == nil -> value wasn't set in the original config
			// Only update the config if cur != def
			return ret(), nil
		}
		return nil, nil
	default:
		return nil, fmt.Errorf("unhandled node type: %v", kind)
	}
}

func coalesceFunc[T any, U comparable](fn func(T) U, vals ...T) U {
	var zero U
	for _, v := range vals {
		if u := fn(v); u != zero {
			return u
		}
	}
	return zero
}

func unwrapDocument(n *yaml.Node) *yaml.Node {
	if n == nil {
		return nil
	}
	if n.Kind == yaml.DocumentNode {
		if len(n.Content) == 0 {
			return nil
		}
		return n.Content[0]
	}
	return n
}

func unwrapMapping(n *yaml.Node) map[string]*yaml.Node {
	if n == nil {
		return nil
	}
	ret := make(map[string]*yaml.Node)
	for i := 0; i < len(n.Content); i += 2 {
		k := n.Content[i].Value
		v := n.Content[i+1]
		ret[k] = v
	}
	return ret
}

func unwrapScalar(n *yaml.Node) *string {
	if n == nil {
		return nil
	}
	return &n.Value
}
