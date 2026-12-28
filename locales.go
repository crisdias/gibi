package main

import (
	"bytes"
	"embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"strings"
)

//go:embed locales
var localeFiles embed.FS

const localeMarker = "__GIBI_LOCALES__"

type locale struct {
	Name     string                     `json:"name"`
	Messages map[string]json.RawMessage `json:"messages"`
	Flag     string                     `json:"flag,omitempty"`
}

func loadLocales() (map[string]locale, error) {
	files, err := fs.Glob(localeFiles, "locales/*.json")
	if err != nil {
		return nil, err
	}
	locales := make(map[string]locale, len(files))
	for _, file := range files {
		data, err := localeFiles.ReadFile(file)
		if err != nil {
			return nil, err
		}
		var translation locale
		if err := json.Unmarshal(data, &translation); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		stem := strings.TrimSuffix(file, ".json")
		flag, err := localeFiles.ReadFile(stem + ".svg")
		switch {
		case err == nil:
			translation.Flag = "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString(flag)
		case errors.Is(err, fs.ErrNotExist):
			translation.Flag = ""
		default:
			return nil, err
		}
		locales[strings.TrimPrefix(stem, "locales/")] = translation
	}
	return locales, nil
}

func injectLocales(source []byte, locales map[string]locale) ([]byte, error) {
	marker := []byte(localeMarker)
	if bytes.Count(source, marker) != 1 {
		return nil, fmt.Errorf("index.html must contain exactly one %s marker", marker)
	}
	data, err := json.Marshal(locales)
	if err != nil {
		return nil, err
	}
	return bytes.Replace(source, marker, data, 1), nil
}
