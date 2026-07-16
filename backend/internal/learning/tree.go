package learning

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"
)

const (
	MaxSections = 64
	MaxModules  = 256
	MaxLessons  = 2048
)

func (service *Service) UpdateCourseTree(ctx context.Context, expectedRevision int32, course Course) (Course, error) {
	if expectedRevision <= 0 {
		return Course{}, ErrInvalidTree
	}
	course.Title = strings.TrimSpace(course.Title)
	seenSections := make(map[string]struct{})
	seenModules := make(map[string]struct{})
	seenLessons := make(map[string]struct{})
	seenSlugs := make(map[string]struct{})
	totalModules := 0
	totalLessons := 0
	if course.Title == "" || utf8.RuneCountInString(course.Title) > 160 || len(course.Sections) > MaxSections {
		return Course{}, ErrInvalidTree
	}
	for sectionIndex := range course.Sections {
		section := &course.Sections[sectionIndex]
		section.Title = strings.TrimSpace(section.Title)
		section.Position = sectionIndex
		if section.Title == "" || utf8.RuneCountInString(section.Title) > 160 || duplicateNonEmptyID(seenSections, section.ID) {
			return Course{}, ErrInvalidTree
		}
		totalModules += len(section.Modules)
		for moduleIndex := range section.Modules {
			module := &section.Modules[moduleIndex]
			module.Title = strings.TrimSpace(module.Title)
			module.Position = moduleIndex
			if module.Title == "" || utf8.RuneCountInString(module.Title) > 160 || duplicateNonEmptyID(seenModules, module.ID) {
				return Course{}, ErrInvalidTree
			}
			totalLessons += len(module.Lessons)
			for lessonIndex := range module.Lessons {
				lesson := &module.Lessons[lessonIndex]
				lesson.Position = lessonIndex
				lesson.Slug = strings.TrimSpace(strings.ToLower(lesson.Slug))
				lesson.Title = strings.TrimSpace(lesson.Title)
				lesson.Summary = strings.TrimSpace(lesson.Summary)
				if duplicateNonEmptyID(seenLessons, lesson.ID) || !validLessonSlug(lesson.Slug) {
					return Course{}, ErrInvalidTree
				}
				if _, exists := seenSlugs[lesson.Slug]; exists {
					return Course{}, ErrInvalidTree
				}
				seenSlugs[lesson.Slug] = struct{}{}
				if lesson.ID == "" && (lesson.Title == "" || utf8.RuneCountInString(lesson.Title) > 200 || utf8.RuneCountInString(lesson.Summary) > 500) {
					return Course{}, fmt.Errorf("%w: new lessons require valid title and summary", ErrInvalidTree)
				}
			}
		}
	}
	if totalModules > MaxModules || totalLessons > MaxLessons {
		return Course{}, ErrInvalidTree
	}
	return service.store.UpdateCourseTree(ctx, expectedRevision, course)
}

func duplicateNonEmptyID(seen map[string]struct{}, id string) bool {
	if id == "" {
		return false
	}
	if _, exists := seen[id]; exists {
		return true
	}
	seen[id] = struct{}{}
	return false
}

func validLessonSlug(slug string) bool {
	if slug == "" || len(slug) > 120 || slug[0] == '-' || slug[len(slug)-1] == '-' {
		return false
	}
	previousDash := false
	for _, character := range slug {
		if character == '-' {
			if previousDash {
				return false
			}
			previousDash = true
			continue
		}
		previousDash = false
		if (character >= 'a' && character <= 'z') || (character >= '0' && character <= '9') {
			continue
		}
		return false
	}
	return true
}
