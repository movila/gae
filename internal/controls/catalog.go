// Package controls loads the embedded catalog and validates repository adoption.
package controls

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"
	"sync"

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
	if node.Kind == 0 {
		return nil, nil
	}
	var d declaration
	if err := decodeMapping(node, &d); err != nil {
		return nil, err
	}
	c, err := embeddedCatalog()
	if err != nil {
		return nil, fmt.Errorf("load embedded catalog: %w", err)
	}
	if d.CatalogVersion != c.Version {
		return nil, fmt.Errorf("catalogVersion %q does not match embedded version %q", d.CatalogVersion, c.Version)
	}
	if d.CatalogDigest != manifestDigest {
		return nil, fmt.Errorf("catalogDigest does not match embedded digest %s", manifestDigest)
	}
	adoption := &Adoption{Digest: manifestDigest}
	if d.Adopted.Kind != 0 && d.Adopted.Kind != yaml.SequenceNode {
		return nil, fmt.Errorf("adopted must be a YAML sequence")
	}
	seen := make(map[string]bool, len(d.Adopted.Content))
	for i, child := range d.Adopted.Content {
		var e entry
		if err := decodeMapping(*child, &e); err != nil {
			return nil, fmt.Errorf("adopted entry %d: %w", i+1, err)
		}
		if seen[e.ID] {
			return nil, fmt.Errorf("duplicate adopted control %q", e.ID)
		}
		seen[e.ID] = true
		def, err := c.validateEntry(e)
		if err != nil {
			return nil, err
		}
		if e.ID == ModularityID {
			var settings Modularity
			if err := settings.load(def, e.Parameters); err != nil {
				return nil, fmt.Errorf("%s parameters: %w", e.ID, err)
			}
			adoption.Modularity = &settings
		}
	}
	return adoption, nil
}

func (c catalog) validateEntry(e entry) (definition, error) {
	for _, def := range c.Controls {
		if def.ID != e.ID {
			continue
		}
		if e.Version != def.Version {
			return definition{}, fmt.Errorf("%s version %q is unsupported (embedded version %q)", e.ID, e.Version, def.Version)
		}
		if !slices.Contains(def.SupportedModes, e.Mode) {
			return definition{}, fmt.Errorf("%s mode %q is unsupported (available modes %v)", e.ID, e.Mode, def.SupportedModes)
		}
		return def, nil
	}
	return definition{}, fmt.Errorf("unknown adopted control %q", e.ID)
}

func (m *Modularity) load(def definition, node yaml.Node) error {
	params := struct {
		MaxFileLines int `yaml:"maxFileLines"`
	}{}
	if node.Kind != 0 {
		if err := decodeMapping(node, &params); err != nil {
			return err
		}
	}
	if len(node.Content) == 0 {
		params.MaxFileLines = def.Parameters["maxFileLines"]
	}
	if params.MaxFileLines <= 0 {
		return fmt.Errorf("maxFileLines must be positive")
	}
	m.MaxFileLines = params.MaxFileLines
	return nil
}

func decodeMapping(node yaml.Node, dst any) error {
	if node.Kind != yaml.MappingNode {
		return fmt.Errorf("expected a YAML mapping")
	}
	data, err := yaml.Marshal(&node)
	if err != nil {
		return err
	}
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	return decoder.Decode(dst)
}
