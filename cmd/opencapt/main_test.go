package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDryRun(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sample.pbm")
	data := append([]byte("P4\n# test\n8 3\n"), 0x20, 0x81, 0x00)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := run([]string{"print", "--dry-run", path}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "SCoA round-trip OK: 8x3, 3 raster bytes") {
		t.Fatal(out.String())
	}
}

func TestMalformedPBM(t *testing.T) {
	for _, input := range []string{"P1\n8 1\n", "P4\n9 1\n", "P4\n8 1\n", "P4\n8 1\nxz", "P4\n8 7041\n"} {
		if _, err := parsePBM(strings.NewReader(input)); err == nil {
			t.Errorf("accepted malformed input %q", input)
		}
	}
}
