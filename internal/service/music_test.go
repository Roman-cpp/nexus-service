package service

import "testing"

func TestSniffAudio(t *testing.T) {
	cases := []struct {
		name string
		head string
		want string
	}{
		{"MP3 с ID3", "ID3\x04\x00\x00\x00\x00\x00\x00", "audio/mpeg"},
		{"MP3 без тегов", "\xff\xfb\x90\x64", "audio/mpeg"},
		{"AAC ADTS", "\xff\xf1\x50\x80", "audio/aac"},
		{"M4A", "\x00\x00\x00\x20ftypM4A ", "audio/mp4"},
		{"OGG", "OggS\x00\x02", "audio/ogg"},
		{"FLAC", "fLaC\x00\x00\x00\x22", "audio/flac"},
		{"WAV", "RIFF\x24\x08\x00\x00WAVEfmt ", "audio/wav"},
		{"WebM", "\x1a\x45\xdf\xa3\x9f", "audio/webm"},
		{"AVI — тоже RIFF", "RIFF\x24\x08\x00\x00AVI LIST", ""},
		{"PDF", "%PDF-1.7\n", ""},
		{"пусто", "", ""},
	}
	for _, c := range cases {
		if got := sniffAudio([]byte(c.head)); got != c.want {
			t.Errorf("%s: sniffAudio(%q) = %q, want %q", c.name, c.head, got, c.want)
		}
	}
}
