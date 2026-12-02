package vire

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"

	"vire/schemas"
)

type captureSetup map[string]json.RawMessage

func applyCaptureSetup(config Config, configHash string, setup captureSetup) (Config, string, error) {
	if len(setup) == 0 {
		return config, configHash, nil
	}
	saved, err := json.Marshal(config)
	if err != nil {
		return Config{}, "", err
	}
	var properties map[string]json.RawMessage
	if err := json.Unmarshal(saved, &properties); err != nil {
		return Config{}, "", err
	}
	for key, value := range setup {
		if !schemas.CaptureSetupField(key) {
			return Config{}, "", fmt.Errorf("capture setup cannot set %q", key)
		}
		properties[key] = value
	}
	merged, err := json.Marshal(properties)
	if err != nil {
		return Config{}, "", err
	}
	var effective Config
	if err := decode(bytes.NewReader(merged), &effective); err != nil {
		return Config{}, "", fmt.Errorf("capture setup: %w", err)
	}
	effective.Masks = addUnique(slices.Clone(config.Masks), effective.Masks...)
	effective.Redact = addUnique(slices.Clone(config.Redact), effective.Redact...)
	setupJSON, err := json.Marshal(setup)
	if err != nil {
		return Config{}, "", err
	}
	return effective, digest(append([]byte(configHash+"\x00"), setupJSON...)), nil
}
