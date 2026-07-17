package projectlib

import (
	"archive/zip"
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"
)

type zipEntry struct {
	name string
	data []byte
	mode os.FileMode
}

func TestParseZIPNormalizesWrapperAndClassifiesFiles(t *testing.T) {
	t.Parallel()
	source := buildZIP(t,
		zipEntry{name: "owner-repo-deadbeef/README.md", data: []byte("# Проект\n\nОписание")},
		zipEntry{name: "owner-repo-deadbeef/cmd/app/main.go", data: []byte("package main\n")},
		zipEntry{name: "owner-repo-deadbeef/logo.bin", data: []byte{'a', 0, 'b'}},
	)
	files, err := ParseZIP(source)
	if err != nil {
		t.Fatalf("ParseZIP() error = %v", err)
	}
	if len(files) != 3 || files[0].Path != "README.md" || !files[0].README || !files[0].Viewable || files[0].Language != "markdown" {
		t.Fatalf("README = %+v, files = %d", files[0], len(files))
	}
	if files[1].Path != "cmd/app/main.go" || files[1].Language != "go" || files[1].LineCount != 2 {
		t.Fatalf("Go file = %+v", files[1])
	}
	if files[2].Viewable {
		t.Fatalf("binary file = %+v", files[2])
	}
}

func TestParseZIPRejectsUnsafePathsAndSpecialFiles(t *testing.T) {
	t.Parallel()
	for name, entry := range map[string]zipEntry{
		"parent traversal": {name: "../secret", data: []byte("x")},
		"absolute":         {name: "/etc/passwd", data: []byte("x")},
		"windows drive":    {name: "C:/secret", data: []byte("x")},
		"backslash":        {name: `dir\secret`, data: []byte("x")},
		"empty segment":    {name: "dir//file", data: []byte("x")},
		"symlink":          {name: "link", data: []byte("target"), mode: os.ModeSymlink | 0o777},
		"named pipe":       {name: "pipe", data: []byte("x"), mode: os.ModeNamedPipe | 0o600},
		"socket":           {name: "socket", data: []byte("x"), mode: os.ModeSocket | 0o600},
		"device":           {name: "device", data: []byte("x"), mode: os.ModeDevice | 0o600},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := ParseZIP(buildZIP(t, entry)); !errors.Is(err, ErrArchiveRejected) {
				t.Fatalf("ParseZIP() error = %v", err)
			}
		})
	}
}

func TestParseZIPEnforcesByteAndSizeLimits(t *testing.T) {
	if _, err := ParseZIP(make([]byte, MaxArchiveBytes+1)); !errors.Is(err, ErrArchiveRejected) {
		t.Fatalf("compressed-size error = %v", err)
	}
	if _, err := ParseZIP(buildZIP(t, zipEntry{
		name: "oversized.bin", data: make([]byte, MaxFileBytes+1),
	})); !errors.Is(err, ErrArchiveRejected) || !strings.Contains(err.Error(), "file limit") {
		t.Fatalf("per-file error = %v", err)
	}
	if _, err := ParseZIP(buildZIP(t, zipEntry{
		name: strings.Repeat("x", MaxPathBytes+1), data: []byte("x"),
	})); !errors.Is(err, ErrArchiveRejected) || !strings.Contains(err.Error(), "path limit") {
		t.Fatalf("path-length error = %v", err)
	}

	const fileCount = 7
	entries := make([]zipEntry, fileCount)
	entrySize := MaxExpandedBytes/fileCount + 1
	for index := range entries {
		entries[index] = zipEntry{
			name: "expanded/file-" + decimal(index),
			data: moderatelyCompressible(entrySize, uint32(index+1)),
		}
	}
	if _, err := ParseZIP(buildZIP(t, entries...)); !errors.Is(err, ErrArchiveRejected) || !strings.Contains(err.Error(), "expanded size") {
		t.Fatalf("expanded-size error = %v", err)
	}
}

func TestParseZIPRejectsNormalizationDuplicateAndCompressionBomb(t *testing.T) {
	t.Parallel()
	duplicate := buildZIP(t,
		zipEntry{name: "e\u0301.txt", data: []byte("one")},
		zipEntry{name: "é.txt", data: []byte("two")},
	)
	if _, err := ParseZIP(duplicate); !errors.Is(err, ErrArchiveRejected) {
		t.Fatalf("normalization duplicate error = %v", err)
	}

	bomb := buildZIP(t, zipEntry{name: "bomb.txt", data: bytes.Repeat([]byte("a"), 256<<10)})
	if _, err := ParseZIP(bomb); !errors.Is(err, ErrArchiveRejected) {
		t.Fatalf("compression bomb error = %v", err)
	}
}

func TestParseZIPEnforcesCountAndDepth(t *testing.T) {
	t.Parallel()
	entries := make([]zipEntry, MaxFiles+1)
	for index := range entries {
		entries[index] = zipEntry{name: "files/" + strings.Repeat("x", index%8) + string(rune('a'+index%26)) + "-" + decimal(index), data: []byte("x")}
	}
	if _, err := ParseZIP(buildZIP(t, entries...)); !errors.Is(err, ErrArchiveRejected) {
		t.Fatalf("file-count error = %v", err)
	}

	deep := strings.Repeat("segment/", MaxPathDepth+1) + "file.go"
	if _, err := ParseZIP(buildZIP(t, zipEntry{name: deep, data: []byte("package p")})); !errors.Is(err, ErrArchiveRejected) {
		t.Fatalf("depth error = %v", err)
	}
}

func TestParseZIPSelectsOneDeterministicRootREADME(t *testing.T) {
	t.Parallel()
	files, err := ParseZIP(buildZIP(t,
		zipEntry{name: "sample/readme.md", data: []byte("lower")},
		zipEntry{name: "sample/README.md", data: []byte("canonical")},
	))
	if err != nil {
		t.Fatalf("ParseZIP() error = %v", err)
	}
	readmes := make([]string, 0, 1)
	for _, file := range files {
		if file.README {
			readmes = append(readmes, file.Path)
		}
	}
	if len(readmes) != 1 || readmes[0] != "README.md" {
		t.Fatalf("README files = %v", readmes)
	}
}

func FuzzParseZIPNeverReturnsUnsafeManifest(f *testing.F) {
	f.Add(uint8(0), "", []byte{})
	f.Add(uint8(0), "", []byte("not a zip"))
	f.Add(uint8(1), "repo/main.go", []byte("package main\n"))
	f.Add(uint8(1), "../escape", []byte("x"))
	f.Fuzz(func(t *testing.T, mode uint8, path string, payload []byte) {
		if len(path) > MaxPathBytes*2 || len(payload) > MaxArchiveBytes+1 {
			t.Skip()
		}
		source := payload
		if mode%2 == 1 {
			if strings.HasSuffix(path, "/") {
				payload = nil
			}
			source = buildZIP(t, zipEntry{name: path, data: payload})
		}
		files, err := ParseZIP(source)
		if err != nil {
			return
		}
		if len(files) == 0 || len(files) > MaxFiles {
			t.Fatalf("accepted file count = %d", len(files))
		}
		var total int64
		readmes := 0
		seen := map[string]bool{}
		for _, file := range files {
			normalized, normalizeErr := NormalizeFilePath(file.Path)
			if normalizeErr != nil || normalized != file.Path || seen[file.Path] {
				t.Fatalf("unsafe accepted path %q, normalized %q, error %v", file.Path, normalized, normalizeErr)
			}
			seen[file.Path] = true
			if file.Size < 0 || file.Size > MaxFileBytes || int64(len(file.Data)) != file.Size {
				t.Fatalf("unsafe accepted file size %d/%d", file.Size, len(file.Data))
			}
			total += file.Size
			if file.README {
				readmes++
			}
		}
		if total > MaxExpandedBytes {
			t.Fatalf("accepted expanded bytes = %d", total)
		}
		if readmes > 1 {
			t.Fatalf("accepted README files = %d", readmes)
		}
	})
}

func moderatelyCompressible(size int, seed uint32) []byte {
	data := make([]byte, size)
	state := seed
	for index := range data {
		if index%5 != 0 {
			data[index] = 'a'
			continue
		}
		state = state*1664525 + 1013904223
		data[index] = byte(state >> 24)
	}
	return data
}

type zipTesting interface {
	Helper()
	Fatalf(string, ...any)
}

func buildZIP(t zipTesting, entries ...zipEntry) []byte {
	t.Helper()
	var output bytes.Buffer
	writer := zip.NewWriter(&output)
	for _, entry := range entries {
		header := &zip.FileHeader{Name: entry.name, Method: zip.Deflate}
		if entry.mode != 0 {
			header.SetMode(entry.mode)
		}
		file, err := writer.CreateHeader(header)
		if err != nil {
			t.Fatalf("create ZIP entry: %v", err)
		}
		if _, err := file.Write(entry.data); err != nil {
			t.Fatalf("write ZIP entry: %v", err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close ZIP: %v", err)
	}
	return output.Bytes()
}

func decimal(value int) string {
	if value == 0 {
		return "0"
	}
	var digits [20]byte
	index := len(digits)
	for value > 0 {
		index--
		digits[index] = byte('0' + value%10)
		value /= 10
	}
	return string(digits[index:])
}
