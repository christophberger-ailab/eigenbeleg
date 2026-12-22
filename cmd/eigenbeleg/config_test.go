package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
	"github.com/laurent22/toml-go"
)

const winPath = `C:\Users\me\Bilder\sig "neu".png`

func TestWriteConfigCUE(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "config.cue")
	// A missing file is created.
	if err := writeConfig(path, setting{"signature", "/a/sig.png"}); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(path, []byte("// my settings\naddr: \"localhost:1\"\nsignature: \"/a/sig.png\"\n"), 0o600)
	if err := writeConfig(path, setting{"signature", winPath}, setting{"header", "/b/head.jpg"}); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), "// my settings") {
		t.Errorf("comment lost:\n%s", data)
	}
	v := cuecontext.New().CompileBytes(data)
	for key, want := range map[string]string{"addr": "localhost:1", "signature": winPath, "header": "/b/head.jpg"} {
		if got, err := v.LookupPath(cue.ParsePath(key)).String(); err != nil || got != want {
			t.Errorf("%s = %q, %v; want %q", key, got, err, want)
		}
	}
}

func TestWriteConfigTOML(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	os.WriteFile(path, []byte("# my settings\nsignature = \"/a/sig.png\"\naddr = \"localhost:1\"\n\n[extra]\nheader = \"keep\"\n"), 0o600)
	if err := writeConfig(path, setting{"signature", winPath}, setting{"header", "/b/head.jpg"}); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	var p toml.Parser
	doc := p.Parse(string(data))
	for key, want := range map[string]string{"addr": "localhost:1", "signature": winPath, "header": "/b/head.jpg", "extra.header": "keep"} {
		if got := doc.GetString(key); got != want {
			t.Errorf("%s = %q; want %q\n%s", key, got, want, data)
		}
	}
	if !strings.HasPrefix(string(data), "# my settings\n") {
		t.Errorf("comment lost:\n%s", data)
	}
}
