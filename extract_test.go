package main

import (
	"archive/tar"
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSafePath(t *testing.T) {
	cases := []struct {
		name    string
		entry   string
		wantErr bool
	}{
		{name: "plain file", entry: "logs/nginx.log"},
		{name: "leading dot slash", entry: "./logs/nginx.log"},
		{name: "nested", entry: "a/b/c.txt"},
		{name: "absolute", entry: "/etc/passwd", wantErr: true},
		{name: "parent", entry: "../escape.txt", wantErr: true},
		{name: "hidden parent", entry: "logs/../../escape.txt", wantErr: true},
		{name: "drive prefix", entry: "C:/windows/system32", wantErr: true},
		{name: "empty", entry: "", wantErr: true},
		{name: "dot only", entry: ".", wantErr: true},
	}
	dest := t.TempDir()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := SafePath(dest, tc.entry)
			if tc.wantErr {
				if !errors.Is(err, ErrUnsafePath) {
					t.Fatalf("SafePath(%q) error = %v, want ErrUnsafePath", tc.entry, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("SafePath(%q) unexpected error: %v", tc.entry, err)
			}
			if !strings.HasPrefix(got, dest+string(filepath.Separator)) {
				t.Fatalf("SafePath(%q) = %q, want a path under %q", tc.entry, got, dest)
			}
		})
	}
}

func buildTar(t *testing.T, headers []tar.Header, bodies map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for _, hdr := range headers {
		h := hdr
		body := bodies[h.Name]
		h.Size = int64(len(body))
		if err := tw.WriteHeader(&h); err != nil {
			t.Fatalf("write header %q: %v", h.Name, err)
		}
		if _, err := tw.Write([]byte(body)); err != nil {
			t.Fatalf("write body %q: %v", h.Name, err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatalf("close tar: %v", err)
	}
	return buf.Bytes()
}

func TestExtractRoundTrip(t *testing.T) {
	headers := []tar.Header{
		{Name: "nginx-logs", Typeflag: tar.TypeDir, Mode: 0o755},
		{Name: "nginx-logs/2024-05-01.log", Typeflag: tar.TypeReg, Mode: 0o644},
		{Name: "nginx-logs/2024-05-02.log", Typeflag: tar.TypeReg, Mode: 0o644},
	}
	bodies := map[string]string{
		"nginx-logs/2024-05-01.log": "127.0.0.1 - - \"GET /\" 200\n",
		"nginx-logs/2024-05-02.log": "127.0.0.1 - - \"GET /health\" 200\n",
	}
	dest := t.TempDir()
	stats, err := Extract(bytes.NewReader(buildTar(t, headers, bodies)), Options{Dest: dest})
	if err != nil {
		t.Fatalf("Extract: %v", err)
	}
	if stats.Files != 2 || stats.Dirs != 1 {
		t.Fatalf("stats = %+v, want 2 files and 1 dir", stats)
	}
	got, err := os.ReadFile(filepath.Join(dest, "nginx-logs", "2024-05-01.log"))
	if err != nil {
		t.Fatalf("read extracted file: %v", err)
	}
	if string(got) != bodies["nginx-logs/2024-05-01.log"] {
		t.Fatalf("content = %q", got)
	}
}

func TestExtractRejectsParentPath(t *testing.T) {
	headers := []tar.Header{{Name: "../escape.log", Typeflag: tar.TypeReg, Mode: 0o644}}
	bodies := map[string]string{"../escape.log": "x"}
	dest := t.TempDir()
	_, err := Extract(bytes.NewReader(buildTar(t, headers, bodies)), Options{Dest: dest})
	if !errors.Is(err, ErrUnsafePath) {
		t.Fatalf("Extract error = %v, want ErrUnsafePath", err)
	}
	if _, statErr := os.Stat(filepath.Join(dest, "..", "escape.log")); statErr == nil {
		t.Fatal("escape.log was written outside the destination")
	}
}

func TestExtractDryRunWritesNothing(t *testing.T) {
	headers := []tar.Header{{Name: "note.txt", Typeflag: tar.TypeReg, Mode: 0o644}}
	bodies := map[string]string{"note.txt": "hello"}
	dest := t.TempDir()
	stats, err := Extract(bytes.NewReader(buildTar(t, headers, bodies)), Options{Dest: dest, DryRun: true})
	if err != nil {
		t.Fatalf("Extract: %v", err)
	}
	if stats.Files != 1 {
		t.Fatalf("stats.Files = %d, want 1", stats.Files)
	}
	if _, err := os.Stat(filepath.Join(dest, "note.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("note.txt exists after a dry run: %v", err)
	}
}
