package learning

import (
	"errors"
	"net/url"
	"strings"
)

func normalizeVideoURL(raw string) (string, string, error) {
	parsed, err := url.ParseRequestURI(strings.TrimSpace(raw))
	if err != nil || parsed.Scheme != "https" || parsed.User != nil || parsed.Port() != "" || parsed.RawPath != "" || parsed.Fragment != "" {
		return "", "", errors.New("video URL must be an absolute HTTPS URL")
	}

	host := strings.ToLower(parsed.Hostname())
	var videoID string
	switch host {
	case "youtube.com", "www.youtube.com", "m.youtube.com":
		segments := splitURLPath(parsed.Path)
		switch {
		case len(segments) == 1 && segments[0] == "watch":
			values, ok := parsed.Query()["v"]
			if !ok || len(values) != 1 {
				return "", "", errors.New("YouTube watch URL must contain one video ID")
			}
			videoID = values[0]
		case len(segments) == 2 && (segments[0] == "shorts" || segments[0] == "embed"):
			videoID = segments[1]
		default:
			return "", "", errors.New("unsupported YouTube URL path")
		}
	case "youtu.be":
		segments := splitURLPath(parsed.Path)
		if len(segments) != 1 {
			return "", "", errors.New("unsupported YouTube short URL path")
		}
		videoID = segments[0]
	default:
		return "", "", errors.New("unsupported video provider")
	}
	if !validYouTubeID(videoID) {
		return "", "", errors.New("invalid YouTube video ID")
	}
	return "youtube", videoID, nil
}

func splitURLPath(path string) []string {
	trimmed := strings.Trim(path, "/")
	if trimmed == "" {
		return nil
	}
	return strings.Split(trimmed, "/")
}

func validYouTubeID(value string) bool {
	if len(value) != 11 {
		return false
	}
	for _, character := range value {
		if (character >= 'a' && character <= 'z') || (character >= 'A' && character <= 'Z') || (character >= '0' && character <= '9') || character == '_' || character == '-' {
			continue
		}
		return false
	}
	return true
}

func canonicalVideoURL(provider, videoID string) string {
	if provider != "youtube" || !validYouTubeID(videoID) {
		return ""
	}
	return "https://www.youtube.com/watch?v=" + videoID
}

func videoEmbedURL(provider, videoID string) string {
	if provider != "youtube" || !validYouTubeID(videoID) {
		return ""
	}
	return "https://www.youtube-nocookie.com/embed/" + videoID
}
