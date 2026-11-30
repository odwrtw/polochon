package ffprobe

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	polochon "github.com/odwrtw/polochon/lib"
)

func mockFFProbe(t *testing.T, out string, err error) {
	t.Helper()
	orig := runFFProbe
	t.Cleanup(func() { runFFProbe = orig })
	runFFProbe = func(context.Context, string, string) ([]byte, error) {
		return []byte(out), err
	}
}

func newFFProbe(t *testing.T) *FFProbe {
	t.Helper()
	f := &FFProbe{}
	if err := f.Init(nil, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestGuessMetadata(t *testing.T) {
	for _, tc := range []struct {
		name  string
		out   string
		video string
		audio string
	}{
		{
			name:  "h264 aac",
			out:   `{"streams":[{"codec_type":"video","codec_name":"h264"},{"codec_type":"audio","codec_name":"aac"}]}`,
			video: "H.264",
			audio: "AAC",
		},
		{
			name:  "hevc eac3",
			out:   `{"streams":[{"codec_type":"video","codec_name":"hevc"},{"codec_type":"audio","codec_name":"eac3"}]}`,
			video: "H.265",
			audio: "Dolby Digital Plus",
		},
		{
			name: "attached picture skipped",
			out: `{"streams":[
				{"codec_type":"video","codec_name":"mjpeg","disposition":{"attached_pic":1}},
				{"codec_type":"video","codec_name":"av1"},
				{"codec_type":"audio","codec_name":"opus"}]}`,
			video: "AV1",
			audio: "Opus",
		},
		{
			name: "default audio stream",
			out: `{"streams":[
				{"codec_type":"video","codec_name":"h264"},
				{"codec_type":"audio","codec_name":"aac","disposition":{"default":0}},
				{"codec_type":"audio","codec_name":"truehd","disposition":{"default":1}},
				{"codec_type":"audio","codec_name":"ac3","disposition":{"default":1}}]}`,
			video: "H.264",
			audio: "Dolby TrueHD",
		},
		{
			name:  "xvid",
			out:   `{"streams":[{"codec_type":"video","codec_name":"mpeg4","codec_tag_string":"XVID"},{"codec_type":"audio","codec_name":"mp3"}]}`,
			video: "Xvid",
			audio: "MP3",
		},
		{
			name:  "unknown audio codec",
			out:   `{"streams":[{"codec_type":"video","codec_name":"vp9"},{"codec_type":"audio","codec_name":"pcm_s16le"}]}`,
			video: "VP9",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mockFFProbe(t, tc.out, nil)
			m, err := newFFProbe(t).GuessMetadata(&polochon.File{Path: "video.mkv"})
			if err != nil {
				t.Fatal(err)
			}
			if m.VideoCodec != tc.video || m.AudioCodec != tc.audio {
				t.Fatalf("got video %q audio %q; want video %q audio %q", m.VideoCodec, m.AudioCodec, tc.video, tc.audio)
			}
			if m.Container != "" || m.Quality != "" {
				t.Fatalf("unexpected metadata: %+v", m)
			}
		})
	}
}

func TestGuessMetadataErrors(t *testing.T) {
	execErr := errors.New("exec failed")
	for _, tc := range []struct {
		name string
		file *polochon.File
		out  string
		err  error
		want error
	}{
		{name: "nil file", want: ErrMissingFilePath},
		{name: "empty path", file: &polochon.File{}, want: ErrMissingFilePath},
		{name: "exec error", file: &polochon.File{Path: "v.mkv"}, err: execErr, want: execErr},
		{name: "invalid output", file: &polochon.File{Path: "v.mkv"}, out: "nope", want: ErrInvalidOutput},
		{name: "no streams", file: &polochon.File{Path: "v.mkv"}, out: `{"streams":[]}`, want: polochon.ErrNotAvailable},
		{
			name: "unknown codecs",
			file: &polochon.File{Path: "v.mkv"},
			out:  `{"streams":[{"codec_type":"video","codec_name":"mpeg2video"},{"codec_type":"audio","codec_name":"pcm_s16le"}]}`,
			want: polochon.ErrNotAvailable,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mockFFProbe(t, tc.out, tc.err)
			m, err := newFFProbe(t).GuessMetadata(tc.file)
			if err != tc.want || m != nil {
				t.Fatalf("GuessMetadata() = %+v, %v; want nil, %v", m, err, tc.want)
			}
		})
	}
}

func TestInit(t *testing.T) {
	f := newFFProbe(t)
	if f.binary != defaultBinary || f.timeout != defaultTimeout {
		t.Fatalf("unexpected defaults: %+v", f)
	}

	if err := f.Init([]byte("binary: /opt/ffprobe\ntimeout: 5s\n"), nil); err != nil {
		t.Fatal(err)
	}
	if f.binary != "/opt/ffprobe" || f.timeout != 5*time.Second {
		t.Fatalf("unexpected params: %+v", f)
	}
}

func TestGuess(t *testing.T) {
	v, err := newFFProbe(t).Guess(polochon.File{}, polochon.MovieConfig{}, polochon.ShowConfig{})
	if v != nil || err != polochon.ErrNotAvailable {
		t.Fatalf("Guess() = %v, %v; want nil, ErrNotAvailable", v, err)
	}
}

// TestRealFFProbeError checks that ffprobe's stderr is kept in the error
func TestRealFFProbeError(t *testing.T) {
	if _, err := exec.LookPath(defaultBinary); err != nil {
		t.Skip("ffprobe not available")
	}

	path := filepath.Join(t.TempDir(), "missing.mkv")
	_, err := runFFProbe(context.Background(), defaultBinary, path)
	if err == nil || !strings.Contains(err.Error(), path) {
		t.Fatalf("runFFProbe() error = %v; want it to contain %q", err, path)
	}
}

// TestRealFFProbe runs the actual binaries when they are available
func TestRealFFProbe(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not available")
	}
	if _, err := exec.LookPath(defaultBinary); err != nil {
		t.Skip("ffprobe not available")
	}

	path := filepath.Join(t.TempDir(), "video.avi")
	cmd := exec.Command(ffmpeg, "-v", "error", "-y",
		"-f", "lavfi", "-i", "testsrc=d=1:s=64x64",
		"-f", "lavfi", "-i", "sine=d=1",
		"-c:v", "mpeg4", "-vtag", "XVID", "-c:a", "ac3", path)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Skipf("failed to generate test video: %v: %s", err, out)
	}

	m, err := newFFProbe(t).GuessMetadata(&polochon.File{Path: path})
	if err != nil {
		t.Fatal(err)
	}
	if m.VideoCodec != "Xvid" || m.AudioCodec != "Dolby Digital" {
		t.Fatalf("unexpected metadata: %+v", m)
	}
}
