package bsplayer

import "testing"

func TestDecodeDownloadURL(t *testing.T) {
	for _, tc := range []struct {
		name    string
		id      string
		want    string
		wantErr bool
	}{
		{name: "valid", id: "4:/subtitles/123.gz", want: "http://s4." + bsplayerDomain + "/subtitles/123.gz"},
		{name: "roundtrip", id: mustEncode(t, "http://s12."+bsplayerDomain+"/a/b?c=d"), want: "http://s12." + bsplayerDomain + "/a/b?c=d"},
		{name: "missing separator", id: "4/subtitles", wantErr: true},
		{name: "empty domain", id: ":/subtitles", wantErr: true},
		{name: "relative path", id: "4:subtitles", wantErr: true},
		{name: "foreign host", id: "x.evil.com/?:/", wantErr: true},
		{name: "userinfo", id: "1@evil.com:/", wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := decodeDownloadURL(tc.id)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected an error, got %q", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func mustEncode(t *testing.T, rawURL string) string {
	t.Helper()
	id, err := encodeDownloadID(rawURL)
	if err != nil {
		t.Fatal(err)
	}
	return id
}
