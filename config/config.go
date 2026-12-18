package config

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	myyaml "github.com/JeffFaer/inbox-at-home/yaml"
	yaml "go.yaml.in/yaml/v3"
	"tailscale.com/atomicfile"
)

type Config struct {
	ClientID     string `yaml:"client_id"`
	ClientSecret string `yaml:"client_secret"`
	OAuthToken   string `yaml:"token"`

	raw *yaml.Node `yaml:"-"`
}

func Read(path string, cfg *Config) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	cfg.raw = new(yaml.Node)
	if err := myyaml.Decode(f, cfg.raw, cfg); err != nil {
		return err
	}
	return nil
}

func Write(path string, defaults, config Config) error {
	if config.raw == nil {
		// Default config. Nothing to persist.
		return nil
	}

	original := defaults
	if err := config.raw.Decode(&original); err != nil {
		return fmt.Errorf("could not decode original YAML content. How is this even possible?")
	}
	current := config
	current.raw = nil

	if original == current {
		// Nothing updated. Nothing to persist.
		return nil
	}

	cfg, err := myyaml.Update(config.raw, current, defaults)
	if err != nil {
		return fmt.Errorf("manipulating YAML: %w", err)
	}

	if cfg == nil {
		slog.Warn("YAML manipulation found nothing to update even though original != current. How is this possible?", "original", original, "current", current)
		return nil
	}

	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return fmt.Errorf("could not create directory for config file: %w", err)
	}

	data, err := yaml.Marshal(cfg)
	if err != nil {
		return err
	}

	return atomicfile.WriteFile(path, data, 0600)
}
