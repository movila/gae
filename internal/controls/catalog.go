// Package controls loads the embedded catalog and validates repository adoption.
package controls

import (
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"sync"

	"github.com/movila/gae/internal/yamlcheck"
	"gopkg.in/yaml.v3"
)

const ModularityID = "GAE-ARC-001"

//go:embed catalog.json
var manifest string

var manifestDigest = fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(manifest)))

// Manifest returns the exact bytes pinned by a repository's adoption declaration.
func Manifest() string { return manifest }

type catalog struct {
	Version  string       `json:"version"`
	Controls []definition `json:"controls"`
}

type definition struct {
	ID             string         `json:"id"`
	Version        string         `json:"version"`
	SupportedModes []string       `json:"supportedModes"`
	Parameters     map[string]int `json:"parameters"`
}

var embeddedCatalog = sync.OnceValues(func() (catalog, error) {
	var c catalog
	err := json.Unmarshal([]byte(manifest), &c)
	return c, err
})

type Adoption struct {
	Digest     string
	Modularity *Modularity
}

type Modularity struct {
	MaxFileLines int
}

type declaration struct {
	CatalogVersion string    `yaml:"catalogVersion"`
	CatalogDigest  string    `yaml:"catalogDigest"`
	Adopted        yaml.Node `yaml:"adopted"`
}

type entry struct {
	ID         string    `yaml:"id"`
	Version    string    `yaml:"version"`
	Mode       string    `yaml:"mode"`
	Parameters yaml.Node `yaml:"parameters"`
}

// ParseAdoption validates just spec.controls. Configurations without it keep their
// current behavior. Reference entries in the catalog have no selectable modes.
func ParseAdoption(node yaml.Node) (*Adoption, error) {
	const path = "spec.controls"
	if node.Kind == 0 {
		return nil, nil
	}
	var d declaration
	if err := decodeMapping(node, &d, path); err != nil {
		return nil, err
	}
	c, err := embeddedCatalog()
	if err != nil {
		return nil, fmt.Errorf("load embedded catalog: %w", err)
	}
	if d.CatalogVersion != c.Version {
		return nil, fmt.Errorf("%s.catalogVersion: %q does not match embedded version %q", path, d.CatalogVersion, c.Version)
	}
	if d.CatalogDigest != manifestDigest {
		return nil, fmt.Errorf("%s.catalogDigest: does not match embedded digest %s", path, manifestDigest)
	}
	adoption := &Adoption{Digest: manifestDigest}
	if d.Adopted.Kind != 0 && d.Adopted.Kind != yaml.SequenceNode {
		return nil, fmt.Errorf("%s.adopted: expected a YAML sequence", path)
	}
	seen := make(map[string]bool, len(d.Adopted.Content))
	for i, child := range d.Adopted.Content {
		entryPath := fmt.Sprintf("%s.adopted[%d]", path, i)
		var e entry
		if err := decodeMapping(*child, &e, entryPath); err != nil {
			return nil, err
		}
		if seen[e.ID] {
			return nil, fmt.Errorf("%s.id: duplicate adopted control %q", entryPath, e.ID)
		}
		seen[e.ID] = true
		def, err := c.validateEntry(e, entryPath)
		if err != nil {
			return nil, err
		}
		if e.ID == ModularityID {
			var settings Modularity
			if err := settings.load(def, e.Parameters, entryPath+".parameters"); err != nil {
				return nil, err
			}
			adoption.Modularity = &settings
		}
	}
	return adoption, nil
}

func (c catalog) validateEntry(e entry, path string) (definition, error) {
	for _, def := range c.Controls {
		if def.ID != e.ID {
			continue
		}
		if e.Version != def.Version {
			return definition{}, fmt.Errorf("%s.version: %q is unsupported (embedded version %q)", path, e.Version, def.Version)
		}
		if !slices.Contains(def.SupportedModes, e.Mode) {
			return definition{}, fmt.Errorf("%s.mode: %q is unsupported (available modes %v)", path, e.Mode, def.SupportedModes)
		}
		return def, nil
	}
	return definition{}, fmt.Errorf("%s.id: unknown adopted control %q", path, e.ID)
}

func (m *Modularity) load(def definition, node yaml.Node, path string) error {
	params := struct {
		MaxFileLines int `yaml:"maxFileLines"`
	}{}
	if node.Kind != 0 {
		if err := decodeMapping(node, &params, path); err != nil {
			return err
		}
	}
	if len(node.Content) == 0 {
		params.MaxFileLines = def.Parameters["maxFileLines"]
	}
	if params.MaxFileLines <= 0 {
		return fmt.Errorf("%s.maxFileLines: must be positive", path)
	}
	m.MaxFileLines = params.MaxFileLines
	return nil
}

func decodeMapping(node yaml.Node, dst any, path string) error {
	if node.Kind != yaml.MappingNode {
		return fmt.Errorf("%s: expected a YAML mapping", path)
	}
	if err := yamlcheck.Shape(&node, reflect.TypeOf(dst).Elem(), path); err != nil {
		return err
	}
	if err := node.Decode(dst); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}
