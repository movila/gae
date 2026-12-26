package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"reflect"
	"slices"

	"github.com/movila/gae/internal/attest"
	"github.com/movila/gae/internal/yamlcheck"
	"gopkg.in/yaml.v3"
)

// LoadForDoctor checks the whole file while preserving the runtime loader's defaults.
func LoadForDoctor(dir string) (*Config, bool, error) {
	cfg, found, err := load(dir, validateDocument)
	if err != nil {
		return nil, found, fmt.Errorf("%s: %w", FileName, err)
	}
	defaults := Default()
	for _, option := range []struct {
		path, value string
		allowed     []string
	}{
		{"apiVersion", cfg.APIVersion, []string{defaults.APIVersion}},
		{"kind", cfg.Kind, []string{defaults.Kind}},
		{"spec.ci.attestation.mode", cfg.Spec.CI.Attestation.Mode, []string{attest.ModeKeyless, attest.ModeKey}},
	} {
		if option.value == "" {
			continue
		}
		if !slices.Contains(option.allowed, option.value) {
			return nil, found, fmt.Errorf("%s: %s: unsupported value %q (allowed: %v)", FileName, option.path, option.value, option.allowed)
		}
	}
	return cfg, found, nil
}

func validateDocument(data []byte) error {
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	var doc yaml.Node
	if err := decoder.Decode(&doc); err != nil {
		if errors.Is(err, io.EOF) {
			return nil
		}
		return err
	}
	if err := yamlcheck.Shape(doc.Content[0], reflect.TypeFor[Config](), ""); err != nil {
		return err
	}
	var extra yaml.Node
	switch err := decoder.Decode(&extra); {
	case errors.Is(err, io.EOF):
		return nil
	case err != nil:
		return err
	default:
		return fmt.Errorf("expected one YAML document (extra document at line %d)", extra.Line)
	}
}
