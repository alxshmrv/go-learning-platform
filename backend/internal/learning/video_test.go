package learning

import "testing"

func TestNormalizeVideoURLAcceptsOnlySupportedYouTubeShapes(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		wantID  string
		wantErr bool
	}{
		{name: "watch", value: "https://www.youtube.com/watch?v=dQw4w9WgXcQ", wantID: "dQw4w9WgXcQ"},
		{name: "short", value: "https://youtu.be/dQw4w9WgXcQ?t=10", wantID: "dQw4w9WgXcQ"},
		{name: "shorts", value: "https://youtube.com/shorts/dQw4w9WgXcQ", wantID: "dQw4w9WgXcQ"},
		{name: "http", value: "http://youtube.com/watch?v=dQw4w9WgXcQ", wantErr: true},
		{name: "lookalike_host", value: "https://youtube.com.evil.test/watch?v=dQw4w9WgXcQ", wantErr: true},
		{name: "userinfo", value: "https://youtube.com@evil.test/watch?v=dQw4w9WgXcQ", wantErr: true},
		{name: "encoded_path", value: "https://youtu.be/dQw4w9WgXcQ%2Fevil", wantErr: true},
		{name: "bad_id", value: "https://youtu.be/not-an-id", wantErr: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			provider, videoID, err := normalizeVideoURL(test.value)
			if test.wantErr {
				if err == nil {
					t.Fatalf("normalizeVideoURL(%q) = %q, %q", test.value, provider, videoID)
				}
				return
			}
			if err != nil || provider != "youtube" || videoID != test.wantID {
				t.Fatalf("normalizeVideoURL(%q) = %q, %q, %v", test.value, provider, videoID, err)
			}
			if embed := videoEmbedURL(provider, videoID); embed != "https://www.youtube-nocookie.com/embed/"+test.wantID {
				t.Fatalf("videoEmbedURL() = %q", embed)
			}
		})
	}
}

func FuzzNormalizeVideoURLNeverProducesAnUnsafeEmbed(f *testing.F) {
	for _, seed := range []string{
		"https://www.youtube.com/watch?v=dQw4w9WgXcQ",
		"javascript:alert(1)",
		"https://youtube.com.evil.test/watch?v=dQw4w9WgXcQ",
		"\x00https://youtu.be/dQw4w9WgXcQ",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, value string) {
		provider, videoID, err := normalizeVideoURL(value)
		if err != nil {
			return
		}
		if provider != "youtube" || !validYouTubeID(videoID) {
			t.Fatalf("unsafe normalized value: provider=%q id=%q", provider, videoID)
		}
		if embed := videoEmbedURL(provider, videoID); embed != "https://www.youtube-nocookie.com/embed/"+videoID {
			t.Fatalf("unsafe embed URL %q", embed)
		}
	})
}
