package main

import (
	"bytes"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

var placeholder = regexp.MustCompile(`\{[A-Za-z_][A-Za-z0-9_]*\}`)

func placeholders(message string) map[string]bool {
	names := make(map[string]bool)
	for _, name := range placeholder.FindAllString(message, -1) {
		names[name] = true
	}
	return names
}

func messageForms(t *testing.T, key string, raw json.RawMessage) map[string]string {
	t.Helper()
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatalf("%s: %v", key, err)
	}
	switch message := value.(type) {
	case string:
		return map[string]string{"": message}
	case map[string]any:
		forms := make(map[string]string, len(message))
		for category, value := range message {
			text, ok := value.(string)
			if !ok || category == "" {
				t.Fatalf("%s: invalid plural form %q", key, category)
			}
			forms[category] = text
		}
		if _, ok := forms["other"]; !ok {
			t.Fatalf("%s: plural message needs an other form", key)
		}
		return forms
	default:
		t.Fatalf("%s: expected text or plural forms", key)
		return nil
	}
}

func TestLocaleMessages(t *testing.T) {
	locales, err := loadLocales()
	if err != nil {
		t.Fatal(err)
	}
	baseline, ok := locales["en-US"]
	if !ok || len(baseline.Messages) == 0 {
		t.Fatal("en-US must define the reference messages")
	}
	reference := make(map[string]map[string]string, len(baseline.Messages))
	for key, raw := range baseline.Messages {
		reference[key] = messageForms(t, "en-US."+key, raw)
	}

	for tag, translation := range locales {
		t.Run(tag, func(t *testing.T) {
			if strings.TrimSpace(translation.Name) == "" {
				t.Error("missing locale name")
			}
			for key := range reference {
				if _, ok := translation.Messages[key]; !ok {
					t.Errorf("missing message %s", key)
				}
			}
			for key, raw := range translation.Messages {
				baseForms, ok := reference[key]
				if !ok {
					t.Errorf("unexpected message %s", key)
					continue
				}
				forms := messageForms(t, key, raw)
				_, baseIsPlural := baseForms["other"]
				_, isPlural := forms["other"]
				if baseIsPlural != isPlural {
					t.Errorf("%s: message type differs from en-US", key)
					continue
				}
				for category, message := range forms {
					expected, ok := baseForms[category]
					if !ok {
						expected = baseForms["other"]
					}
					got, want := placeholders(message), placeholders(expected)
					if !maps.Equal(got, want) {
						t.Errorf("%s[%s]: placeholders are %v, want %v", key, category, got, want)
					}
				}
			}
		})
	}
}

func TestIndexServesEmbeddedLocales(t *testing.T) {
	locales, err := loadLocales()
	if err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(locales)
	if err != nil {
		t.Fatal(err)
	}

	request := httptest.NewRequest("GET", "http://"+listenAddress+"/", nil)
	response := httptest.NewRecorder()
	routes().ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("index returned %d", response.Code)
	}
	if !bytes.Contains(response.Body.Bytes(), payload) || strings.Contains(response.Body.String(), localeMarker) {
		t.Fatal("index did not replace the locale marker with the embedded translations")
	}
}

func TestInjectLocalesEscapesInlineScript(t *testing.T) {
	document := []byte("<script>const locales = " + localeMarker + ";</script>")
	got, err := injectLocales(document, map[string]locale{
		"en-US": {
			Name: "English",
			Messages: map[string]json.RawMessage{
				"message": json.RawMessage(`"</script><script>"`),
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Count(got, []byte("<script>")) != 1 || bytes.Count(got, []byte("</script>")) != 1 {
		t.Fatalf("translation changed the script boundaries: %s", got)
	}
}
