// Package ffprobe implements a guesser reading the audio and video codecs of
// a video file using the ffprobe binary.
//
// It only handles the codecs for now. ffprobe also exposes the subtitle
// streams (tags.language, disposition.forced) of every container, so this
// module could take over the embedded subtitles part (Subtitler and
// EmbeddedSubtitles metadata) from mkvinfo, which only handles mkv files. It
// might be a better fit for this, at the cost of depending on the ffprobe
// binary at runtime.
package ffprobe

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os/exec"
	"strings"
	"time"

	"github.com/goccy/go-yaml"

	polochon "github.com/odwrtw/polochon/lib"
)

// Make sure that the module is a guesser
var _ polochon.Guesser = (*FFProbe)(nil)

// Register ffprobe as a Guesser
func init() {
	polochon.RegisterModule(&FFProbe{})
}

// FFProbe errors
var (
	ErrMissingFilePath = errors.New("ffprobe: missing file path")
	ErrInvalidOutput   = errors.New("ffprobe: invalid output")
)

// Module constants
const (
	moduleName     = "ffprobe"
	defaultBinary  = "ffprobe"
	defaultTimeout = 30 * time.Second
)

var videoCodecs = map[string]string{
	"h264": "H.264",
	"hevc": "H.265",
	"av1":  "AV1",
	"vp9":  "VP9",
	"vc1":  "VC-1",
}

var audioCodecs = map[string]string{
	"truehd": "Dolby TrueHD",
	"dts":    "DTS",
	"flac":   "FLAC",
	"opus":   "Opus",
	"eac3":   "Dolby Digital Plus",
	"ac3":    "Dolby Digital",
	"aac":    "AAC",
	"mp3":    "MP3",
}

// runFFProbe runs ffprobe on a file and returns its JSON output
var runFFProbe = func(ctx context.Context, binary, path string) ([]byte, error) {
	out, err := exec.CommandContext(ctx, binary,
		"-v", "error", "-print_format", "json", "-show_streams", "--", path,
	).Output()

	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && len(exitErr.Stderr) > 0 {
		return nil, fmt.Errorf("ffprobe: %v: %s", err, bytes.TrimSpace(exitErr.Stderr))
	}

	return out, err
}

// Params represents the module params
type Params struct {
	Binary  string        `yaml:"binary"`
	Timeout time.Duration `yaml:"timeout"`
}

// FFProbe reads the codecs of a video file using ffprobe
type FFProbe struct {
	binary  string
	timeout time.Duration
}

// Init implements the Module interface
func (f *FFProbe) Init(params []byte, _ *slog.Logger) error {
	p := &Params{}
	if len(params) > 0 {
		if err := yaml.Unmarshal(params, p); err != nil {
			return err
		}
	}

	return f.InitWithParams(p)
}

// InitWithParams configures the module
func (f *FFProbe) InitWithParams(p *Params) error {
	f.binary = p.Binary
	if f.binary == "" {
		f.binary = defaultBinary
	}

	f.timeout = p.Timeout
	if f.timeout <= 0 {
		f.timeout = defaultTimeout
	}

	return nil
}

// Name implements the Module interface
func (f *FFProbe) Name() string {
	return moduleName
}

// Status implements the Module interface
func (f *FFProbe) Status() (polochon.ModuleStatus, error) {
	if _, err := exec.LookPath(f.binary); err != nil {
		return polochon.StatusFail, err
	}
	return polochon.StatusOK, nil
}

// Guess implements the Guesser interface
func (f *FFProbe) Guess(polochon.File, polochon.MovieConfig, polochon.ShowConfig) (polochon.Video, error) {
	return nil, polochon.ErrNotAvailable
}

type stream struct {
	CodecType   string `json:"codec_type"`
	CodecName   string `json:"codec_name"`
	CodecTag    string `json:"codec_tag_string"`
	Disposition struct {
		Default     int `json:"default"`
		AttachedPic int `json:"attached_pic"`
	} `json:"disposition"`
}

// GuessMetadata implements the Guesser interface
func (f *FFProbe) GuessMetadata(file *polochon.File) (*polochon.VideoMetadata, error) {
	if file == nil || file.Path == "" {
		return nil, ErrMissingFilePath
	}

	ctx, cancel := context.WithTimeout(context.Background(), f.timeout)
	defer cancel()

	out, err := runFFProbe(ctx, f.binary, file.Path)
	if err != nil {
		return nil, err
	}

	var probe struct {
		Streams []stream `json:"streams"`
	}
	if err := json.Unmarshal(out, &probe); err != nil {
		return nil, ErrInvalidOutput
	}

	m := metadata(probe.Streams)
	if m == nil {
		return nil, polochon.ErrNotAvailable
	}

	return m, nil
}

// metadata returns the codecs of the main video stream and of the default
// audio stream, or the first one if none is marked as default
func metadata(streams []stream) *polochon.VideoMetadata {
	var video, audio *stream
	for i := range streams {
		s := &streams[i]
		switch s.CodecType {
		case "video":
			if video == nil && s.Disposition.AttachedPic == 0 {
				video = s
			}
		case "audio":
			if audio == nil || (s.Disposition.Default == 1 && audio.Disposition.Default == 0) {
				audio = s
			}
		}
	}

	m := &polochon.VideoMetadata{}
	if video != nil {
		m.VideoCodec = videoCodec(video)
	}
	if audio != nil {
		m.AudioCodec = audioCodecs[audio.CodecName]
	}

	if m.VideoCodec == "" && m.AudioCodec == "" {
		return nil
	}

	return m
}

func videoCodec(s *stream) string {
	if s.CodecName == "mpeg4" && strings.EqualFold(s.CodecTag, "xvid") {
		return "Xvid"
	}
	return videoCodecs[s.CodecName]
}
