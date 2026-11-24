package videolink

import "testing"

func TestParse(t *testing.T) {
	ok := map[string]string{
		"https://www.youtube.com/watch?v=dQw4w9WgXcQ&t=3": "youtube",
		"youtu.be/dQw4w9WgXcQ":                            "youtube",
		"https://www.youtube.com/shorts/dQw4w9WgXcQ":      "youtube",
		"https://vimeo.com/123456789":                     "vimeo",
		"https://player.vimeo.com/video/123456789":        "vimeo",
		"https://www.loom.com/share/0123456789abcdef0123": "loom",
	}
	for in, provider := range ok {
		v, err := Parse(in)
		if err != nil || v == nil || v.Provider != provider || v.EmbedURL == "" {
			t.Errorf("Parse(%q) = %+v, %v", in, v, err)
		}
	}
	if v, err := Parse("  "); v != nil || err != nil {
		t.Errorf("blank = %+v, %v", v, err)
	}
	for _, in := range []string{
		"https://evil.example/watch?v=dQw4w9WgXcQ", "javascript:alert(1)", "https://youtube.com.evil.io/watch?v=dQw4w9WgXcQ",
		"https://youtube.com/watch?v=short", "https://vimeo.com/abc", "https://loom.com/share/x",
	} {
		if v, err := Parse(in); err == nil {
			t.Errorf("Parse(%q) accepted: %+v", in, v)
		}
	}
}
