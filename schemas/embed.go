package schemas

import (
	"embed"
	"fmt"
	"slices"
)

//go:embed *.schema.json
var files embed.FS

func Read(name string) ([]byte, error) {
	if !slices.Contains([]string{"review", "record", "config", "flow"}, name) {
		return nil, fmt.Errorf("unknown schema %q", name)
	}
	return files.ReadFile(name + ".schema.json")
}
