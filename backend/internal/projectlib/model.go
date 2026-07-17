package projectlib

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

const (
	MaxArchiveBytes        = 10 << 20
	MaxExpandedBytes       = 32 << 20
	MaxFileBytes           = 5 << 20
	MaxViewableBytes       = 512 << 10
	MaxFiles               = 1000
	MaxCompressionRatio    = 100
	MaxPathBytes           = 240
	MaxPathDepth           = 20
	MaxTitleRunes          = 120
	MaxDescriptionRunes    = 2000
	MaxAnnotationBodyRunes = 4000
	MaxTagRunes            = 40
	MaxTagsPerCategory     = 12
	DefaultPageSize        = 20
	MaxPageSize            = 50
)

var (
	ErrInvalid         = errors.New("invalid project library request")
	ErrNotFound        = errors.New("project library resource not found")
	ErrConflict        = errors.New("project library conflict")
	ErrArchiveRejected = errors.New("project archive rejected")
	ErrFileNotViewable = errors.New("project file is not viewable")
	ErrSourceFailure   = errors.New("project source is unavailable")
)

type SourceKind string

const (
	SourceGitHub SourceKind = "github"
	SourceZIP    SourceKind = "zip"
)

type Difficulty string

const (
	DifficultyBeginner     Difficulty = "beginner"
	DifficultyIntermediate Difficulty = "intermediate"
	DifficultyAdvanced     Difficulty = "advanced"
)

type AnnotationKind string

const (
	AnnotationProject AnnotationKind = "project"
	AnnotationFile    AnnotationKind = "file"
	AnnotationLine    AnnotationKind = "line"
)

type Metadata struct {
	Title        string
	Description  string
	Difficulty   Difficulty
	Topics       []string
	Technologies []string
	Practices    []string
}

type Project struct {
	ID                string
	SourceKind        SourceKind
	SourceURL         string
	Metadata          Metadata
	CurrentSnapshotID string
	CreatedAt         time.Time
}

type Snapshot struct {
	ID              string
	ProjectID       string
	Ordinal         int
	CommitSHA       string
	SourceObjectKey string
	CreatedAt       time.Time
}

type File struct {
	SnapshotID string
	Path       string
	ObjectKey  string
	Size       int64
	SHA256     string
	Language   string
	LineCount  int
	Viewable   bool
	README     bool
	Data       []byte
}

type Annotation struct {
	ID         string
	ProjectID  string
	Kind       AnnotationKind
	SnapshotID string
	Path       string
	LineStart  int
	LineEnd    int
	Body       string
	CreatedAt  time.Time
}

type AnnotationInput struct {
	ProjectID  string
	Kind       AnnotationKind
	SnapshotID string
	Path       string
	LineStart  int
	LineEnd    int
	Body       string
}

type Summary struct {
	Project  Project
	Snapshot Snapshot
}

type Detail struct {
	Project     Project
	Snapshot    Snapshot
	Snapshots   []Snapshot
	Files       []File
	Annotations []Annotation
	READMEHTML  string
}

type ViewedFile struct {
	Path      string
	Language  string
	Content   string
	LineCount int
}

type CatalogFilter struct {
	Query        string
	Difficulties []Difficulty
	Topics       []string
	Technologies []string
	Practices    []string
}

type Page struct {
	Projects   []Summary
	NextCursor string
}

type Cursor struct {
	CreatedAt time.Time
	ID        string
	Valid     bool
}

type GitHubArchive struct {
	CanonicalURL string
	CommitSHA    string
	ZIP          []byte
}

func normalizeMetadata(metadata Metadata) (Metadata, error) {
	metadata.Title = strings.TrimSpace(norm.NFC.String(metadata.Title))
	metadata.Description = strings.TrimSpace(norm.NFC.String(metadata.Description))
	if !validText(metadata.Title, 1, MaxTitleRunes) ||
		!validText(metadata.Description, 1, MaxDescriptionRunes) ||
		!validDifficulty(metadata.Difficulty) {
		return Metadata{}, ErrInvalid
	}
	var err error
	if metadata.Topics, err = normalizeTags(metadata.Topics); err != nil {
		return Metadata{}, err
	}
	if metadata.Technologies, err = normalizeTags(metadata.Technologies); err != nil {
		return Metadata{}, err
	}
	if metadata.Practices, err = normalizeTags(metadata.Practices); err != nil {
		return Metadata{}, err
	}
	if len(metadata.Topics) == 0 {
		return Metadata{}, ErrInvalid
	}
	return metadata, nil
}

func normalizeTags(values []string) ([]string, error) {
	if len(values) > MaxTagsPerCategory {
		return nil, ErrInvalid
	}
	result := make([]string, 0, len(values))
	seen := make(map[string]struct{}, len(values))
	for _, value := range values {
		value = strings.TrimSpace(norm.NFC.String(value))
		if !validText(value, 1, MaxTagRunes) {
			return nil, ErrInvalid
		}
		key := strings.ToLower(value)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, value)
	}
	return result, nil
}

func validText(value string, minimum, maximum int) bool {
	return utf8.ValidString(value) && utf8.RuneCountInString(value) >= minimum && utf8.RuneCountInString(value) <= maximum
}

func validDifficulty(value Difficulty) bool {
	return value == DifficultyBeginner || value == DifficultyIntermediate || value == DifficultyAdvanced
}

func pageInput(token string, limit int) (Cursor, int, error) {
	if limit == 0 {
		limit = DefaultPageSize
	}
	if limit < 1 || limit > MaxPageSize {
		return Cursor{}, 0, ErrInvalid
	}
	if token == "" {
		return Cursor{}, limit, nil
	}
	if len(token) > 512 {
		return Cursor{}, 0, ErrInvalid
	}
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return Cursor{}, 0, ErrInvalid
	}
	var payload struct {
		CreatedAt time.Time `json:"createdAt"`
		ID        string    `json:"id"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil || payload.CreatedAt.IsZero() || strings.TrimSpace(payload.ID) == "" {
		return Cursor{}, 0, ErrInvalid
	}
	return Cursor{CreatedAt: payload.CreatedAt.UTC(), ID: payload.ID, Valid: true}, limit, nil
}

func encodeCursor(summary Summary) string {
	raw, _ := json.Marshal(struct {
		CreatedAt time.Time `json:"createdAt"`
		ID        string    `json:"id"`
	}{CreatedAt: summary.Project.CreatedAt.UTC(), ID: summary.Project.ID})
	return base64.RawURLEncoding.EncodeToString(raw)
}
