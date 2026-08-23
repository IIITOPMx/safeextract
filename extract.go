package main

import (
	"archive/tar"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// ErrUnsafePath marks archive entries that try to escape the destination.
var ErrUnsafePath = errors.New("unsafe archive path")

// Options controls a single extraction run.
type Options struct {
	Dest   string
	DryRun bool
	Log    io.Writer
}

// Stats summarises what an extraction run produced.
type Stats struct {
	Files   int
	Dirs    int
	Skipped int
}

// SafePath turns an archive entry name into an absolute path below dest.
// Absolute names, drive prefixes, NUL bytes and parent segments are refused.
func SafePath(dest, name string) (string, error) {
	if name == "" {
		return "", fmt.Errorf("%w: empty entry name", ErrUnsafePath)
	}
	if strings.ContainsRune(name, '\x00') {
		return "", fmt.Errorf("%w: %q contains a NUL byte", ErrUnsafePath, name)
	}
	slash := strings.ReplaceAll(name, "\\", "/")
	if path.IsAbs(slash) {
		return "", fmt.Errorf("%w: %q is absolute", ErrUnsafePath, name)
	}
	if hasVolume(slash) {
		return "", fmt.Errorf("%w: %q has a drive prefix", ErrUnsafePath, name)
	}
	clean := path.Clean(slash)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", fmt.Errorf("%w: %q climbs out of the archive root", ErrUnsafePath, name)
	}
	target := filepath.Join(dest, filepath.FromSlash(clean))
	rel, err := filepath.Rel(dest, target)
	if err != nil {
		return "", fmt.Errorf("%w: %q: %v", ErrUnsafePath, name, err)
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("%w: %q resolves outside %s", ErrUnsafePath, name, dest)
	}
	return target, nil
}

func hasVolume(p string) bool {
	if len(p) < 2 || p[1] != ':' {
		return false
	}
	c := p[0]
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

// Extract streams a tar archive into opts.Dest and refuses unsafe entries.
func Extract(r io.Reader, opts Options) (Stats, error) {
	var stats Stats
	if opts.Log == nil {
		opts.Log = io.Discard
	}
	if err := os.MkdirAll(opts.Dest, 0o755); err != nil {
		return stats, err
	}
	tr := tar.NewReader(r)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return stats, err
		}
		target, err := SafePath(opts.Dest, hdr.Name)
		if err != nil {
			return stats, err
		}
		switch hdr.Typeflag {
		case tar.TypeDir:
			stats.Dirs++
			fmt.Fprintf(opts.Log, "dir  %s\n", hdr.Name)
			if opts.DryRun {
				continue
			}
			if err := os.MkdirAll(target, 0o755); err != nil {
				return stats, err
			}
		case tar.TypeReg:
			stats.Files++
			fmt.Fprintf(opts.Log, "file %s\n", hdr.Name)
			if opts.DryRun {
				continue
			}
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return stats, err
			}
			if err := writeFile(target, tr, hdr.FileInfo().Mode()); err != nil {
				return stats, err
			}
		default:
			stats.Skipped++
			fmt.Fprintf(opts.Log, "skip %s (type %c)\n", hdr.Name, hdr.Typeflag)
		}
	}
	return stats, nil
}

func writeFile(target string, r io.Reader, mode os.FileMode) error {
	perm := mode.Perm()
	if perm == 0 {
		perm = 0o644
	}
	perm &^= 0o111
	f, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, r); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
