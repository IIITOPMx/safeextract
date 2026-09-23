# safeextract

Unpack tar archives without trusting the entry names inside them. Every header is checked before a byte lands on disk, so parent segments, absolute paths, drive letters and NUL bytes abort the run with exit code 3.

```sh
go run . nginx-logs.tar --dir out
file nginx-logs/2024-05-01.log
file nginx-logs/2024-05-02.log
dir  nginx-logs/archive
2 files, 1 dirs, 0 skipped
```

## How it works

`SafePath` rewrites each entry name to forward slashes, rejects anything absolute or containing `..`, then joins it onto the destination and confirms with `filepath.Rel` that the result still sits underneath it. Only after that check does the extractor copy the entry body.

## Options

| flag | default | meaning |
| --- | --- | --- |
| `--dir` | `.` | destination directory, created when missing |
| `--dry-run` | `false` | print the plan and write nothing |
| `--quiet` | `false` | suppress the per-entry log |

## Exit codes

| code | meaning |
| --- | --- |
| `0` | archive extracted |
| `1` | I/O failure while reading or writing |
| `2` | bad command line |
| `3` | unsafe entry rejected |

The run stops at the first offending header, so files written before it stay in place.

## When an entry is refused

```sh
$ go run . bundle.tar --dir out
safeextract: rejected unsafe archive path: "../etc/passwd" climbs out of the archive root
$ echo $?
3
```

## Project layout

```
main.go           flag parsing, exit codes, summary line
extract.go        SafePath guard and the streaming extractor
extract_test.go   table tests for the guard and round-trip extraction
```

## Development and tests

```sh
git clone https://github.com/IIITOPMx/safeextract
go vet ./...
go test ./...
```

Tests build archives in memory with `archive/tar`, so nothing touches the filesystem outside `t.TempDir()`.

## Limitations

- symlinks, devices and fifos are counted as skipped rather than recreated
- file modes keep read and write bits but drop the execute bit
- no compression support; pipe through `gzip -d` first

## License

MIT, see LICENSE.
