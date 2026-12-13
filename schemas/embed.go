package schemas

import (
	"embed"
	"encoding/json"
	"fmt"
	"slices"
)

//go:embed *.schema.json
var files embed.FS

var captureSetupFields = []string{
	"captureImage", "checkout", "cacheBuild", "start", "stop", "prepare", "ready", "port",
	"roles", "viewports", "locales", "webFonts", "masks", "redact", "clock",
}

func CaptureSetupField(name string) bool { return slices.Contains(captureSetupFields, name) }

func Read(name string) ([]byte, error) {
	if name == "capture-setup" {
		return captureSetupSchema()
	}
	if !slices.Contains([]string{"review", "record", "config", "flow"}, name) {
		return nil, fmt.Errorf("unknown schema %q", name)
	}
	return files.ReadFile(name + ".schema.json")
}

func captureSetupSchema() ([]byte, error) {
	data, err := files.ReadFile("config.schema.json")
	if err != nil {
		return nil, err
	}
	var schema map[string]json.RawMessage
	if err := json.Unmarshal(data, &schema); err != nil {
		return nil, err
	}
	var properties map[string]json.RawMessage
	if err := json.Unmarshal(schema["properties"], &properties); err != nil {
		return nil, err
	}
	for name := range properties {
		if !CaptureSetupField(name) {
			delete(properties, name)
		}
	}
	schema["properties"], err = json.Marshal(properties)
	if err != nil {
		return nil, err
	}
	schema["title"] = json.RawMessage(`"Vire capture setup for one review"`)
	delete(schema, "required")
	return json.MarshalIndent(schema, "", "  ")
}
