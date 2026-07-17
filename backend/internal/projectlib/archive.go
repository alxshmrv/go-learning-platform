package projectlib

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

func ParseZIP(source []byte) ([]File, error) {
	if len(source) == 0 || len(source) > MaxArchiveBytes {
		return nil, ErrArchiveRejected
	}
	reader, err := zip.NewReader(bytes.NewReader(source), int64(len(source)))
	if err != nil {
		return nil, fmt.Errorf("%w: invalid ZIP", ErrArchiveRejected)
	}

	files := make([]File, 0, min(len(reader.File), MaxFiles))
	var expanded uint64
	for _, entry := range reader.File {
		path, directory, pathErr := archivePath(entry.Name)
		if pathErr != nil {
			return nil, pathErr
		}
		mode := entry.Mode()
		if mode&os.ModeType != 0 && !mode.IsDir() {
			return nil, fmt.Errorf("%w: special file %q", ErrArchiveRejected, entry.Name)
		}
		if directory || mode.IsDir() {
			continue
		}
		if len(files) >= MaxFiles || entry.UncompressedSize64 > MaxFileBytes {
			return nil, fmt.Errorf("%w: file limit", ErrArchiveRejected)
		}
		if entry.UncompressedSize64 > 0 && (entry.CompressedSize64 == 0 || entry.UncompressedSize64 > entry.CompressedSize64*MaxCompressionRatio) {
			return nil, fmt.Errorf("%w: compression ratio", ErrArchiveRejected)
		}
		expanded += entry.UncompressedSize64
		if expanded > MaxExpandedBytes {
			return nil, fmt.Errorf("%w: expanded size", ErrArchiveRejected)
		}

		body, openErr := entry.Open()
		if openErr != nil {
			return nil, fmt.Errorf("%w: open %q", ErrArchiveRejected, entry.Name)
		}
		data, readErr := io.ReadAll(io.LimitReader(body, MaxFileBytes+1))
		closeErr := body.Close()
		if readErr != nil || closeErr != nil || len(data) > MaxFileBytes || uint64(len(data)) != entry.UncompressedSize64 {
			return nil, fmt.Errorf("%w: read %q", ErrArchiveRejected, entry.Name)
		}
		digest := sha256.Sum256(data)
		files = append(files, File{
			Path: path, Size: int64(len(data)), SHA256: hex.EncodeToString(digest[:]),
			Language: languageForPath(path), Viewable: viewableText(data), LineCount: lineCount(data), Data: data,
		})
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("%w: archive has no files", ErrArchiveRejected)
	}

	stripCommonWrapper(files)
	seen := make(map[string]struct{}, len(files))
	readmeIndex := -1
	for index := range files {
		path, _, pathErr := archivePath(files[index].Path)
		if pathErr != nil {
			return nil, pathErr
		}
		if len(path) > MaxPathBytes || strings.Count(path, "/")+1 > MaxPathDepth {
			return nil, fmt.Errorf("%w: path limit", ErrArchiveRejected)
		}
		if _, duplicate := seen[path]; duplicate {
			return nil, fmt.Errorf("%w: duplicate path %q", ErrArchiveRejected, path)
		}
		seen[path] = struct{}{}
		files[index].Path = path
		if strings.EqualFold(path, "README.md") && (readmeIndex == -1 || path == "README.md" || (files[readmeIndex].Path != "README.md" && path < files[readmeIndex].Path)) {
			readmeIndex = index
		}
		files[index].Language = languageForPath(path)
	}
	if readmeIndex >= 0 {
		files[readmeIndex].README = true
	}
	return files, nil
}

func NormalizeFilePath(value string) (string, error) {
	path, directory, err := archivePath(value)
	if err != nil || directory || len(path) > MaxPathBytes || strings.Count(path, "/")+1 > MaxPathDepth {
		return "", ErrInvalid
	}
	return path, nil
}

func archivePath(value string) (string, bool, error) {
	if value == "" || !utf8.ValidString(value) || strings.Contains(value, "\\") || strings.HasPrefix(value, "/") || strings.ContainsRune(value, 0) {
		return "", false, fmt.Errorf("%w: unsafe path", ErrArchiveRejected)
	}
	value = norm.NFC.String(value)
	for _, char := range value {
		if unicode.IsControl(char) {
			return "", false, fmt.Errorf("%w: control character in path", ErrArchiveRejected)
		}
	}
	directory := strings.HasSuffix(value, "/")
	value = strings.TrimSuffix(value, "/")
	if value == "" || (len(value) >= 2 && ((value[0] >= 'A' && value[0] <= 'Z') || (value[0] >= 'a' && value[0] <= 'z')) && value[1] == ':') {
		return "", false, fmt.Errorf("%w: unsafe path", ErrArchiveRejected)
	}
	segments := strings.Split(value, "/")
	for _, segment := range segments {
		if segment == "" || segment == "." || segment == ".." {
			return "", false, fmt.Errorf("%w: unsafe path", ErrArchiveRejected)
		}
	}
	return strings.Join(segments, "/"), directory, nil
}

func stripCommonWrapper(files []File) {
	if len(files) == 0 {
		return
	}
	first := strings.SplitN(files[0].Path, "/", 2)
	if len(first) != 2 {
		return
	}
	wrapper := first[0]
	for _, file := range files[1:] {
		parts := strings.SplitN(file.Path, "/", 2)
		if len(parts) != 2 || parts[0] != wrapper {
			return
		}
	}
	for index := range files {
		files[index].Path = strings.TrimPrefix(files[index].Path, wrapper+"/")
	}
}

func viewableText(data []byte) bool {
	return len(data) <= MaxViewableBytes && utf8.Valid(data) && !bytes.ContainsRune(data, 0)
}

func lineCount(data []byte) int {
	if len(data) == 0 {
		return 1
	}
	return bytes.Count(data, []byte{'\n'}) + 1
}

func languageForPath(path string) string {
	name := strings.ToLower(filepath.Base(path))
	if name == "dockerfile" || strings.HasPrefix(name, "dockerfile.") {
		return "dockerfile"
	}
	switch strings.ToLower(filepath.Ext(name)) {
	case ".go":
		return "go"
	case ".md", ".markdown":
		return "markdown"
	case ".json":
		return "json"
	case ".yaml", ".yml":
		return "yaml"
	case ".sql":
		return "sql"
	case ".sh", ".bash":
		return "shell"
	case ".html":
		return "html"
	case ".css":
		return "css"
	case ".js", ".mjs", ".cjs":
		return "javascript"
	case ".ts", ".mts", ".cts":
		return "typescript"
	default:
		return "plaintext"
	}
}
