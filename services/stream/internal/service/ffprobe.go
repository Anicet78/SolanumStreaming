package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/Anicet78/SolanumStreaming/stream/internal/domain"
)

func (s *StreamService) rawURL(link string) string {
	return fmt.Sprintf("%s/raw?link=%s&internal_token=%s", s.InternalBase, url.QueryEscape(link), s.InternalToken)
}

type VideoInfo struct {
	Codec         string
	Width, Height int
	PixFmt        string // yuv420p10le = 10 bits
	ColorTransfer string // smpte2084 = HDR10, arib-std-b67 = HLG
	FPS           float64
}

type AudioInfo struct {
	Index    int
	Codec    string
	Channels int
	Language string
	Title    string
}

type SubInfo struct {
	Index    int
	Codec    string
	Language string
	Title    string
	Forced   bool
}

func isTextSubCodec(c string) bool {
	switch c {
	case "subrip", "srt", "ass", "ssa", "webvtt", "mov_text", "text", "microdvd", "subviewer", "sami":
		return true
	}
	return false
}

type Container string

const (
	ContainerMKV     Container = "mkv"
	ContainerMP4     Container = "mp4"
	ContainerUnknown Container = "unknown"
)

func containerFromFormatName(name string) Container {
	for _, n := range strings.Split(name, ",") {
		switch n {
		case "matroska", "webm":
			return ContainerMKV
		case "mov", "mp4":
			return ContainerMP4
		}
	}
	return ContainerUnknown
}

type ProbeResult struct {
	Duration  float64
	Bitrate   int64
	Container Container
	Video     *VideoInfo
	Audio     []AudioInfo
	Subs      []SubInfo
}

type ffprobeOut struct {
	Format struct {
		Duration   string `json:"duration"`
		FormatName string `json:"format_name"`
		BitRate    string `json:"bit_rate"`
	} `json:"format"`
	Streams []struct {
		Index         int               `json:"index"`
		CodecType     string            `json:"codec_type"`
		CodecName     string            `json:"codec_name"`
		Width         int               `json:"width"`
		Height        int               `json:"height"`
		PixFmt        string            `json:"pix_fmt"`
		ColorTransfer string            `json:"color_transfer"`
		Channels      int               `json:"channels"`
		AvgFrameRate  string            `json:"avg_frame_rate"`
		RFrameRate    string            `json:"r_frame_rate"`
		Tags          map[string]string `json:"tags"`
		Disposition   map[string]int    `json:"disposition"`
	} `json:"streams"`
}

func (s *StreamService) probe(ctx context.Context, link string) (*ProbeResult, error) {
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "ffprobe",
		"-v", "error",
		"-print_format", "json",
		"-show_format",
		"-show_streams",
		s.rawURL(link),
	)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("ffprobe: %w: %s", err, stderr.String())
	}

	var raw ffprobeOut
	if err := json.Unmarshal(out, &raw); err != nil {
		return nil, err
	}

	res := &ProbeResult{}
	res.Duration, _ = strconv.ParseFloat(raw.Format.Duration, 64)
	res.Container = containerFromFormatName(raw.Format.FormatName)
	res.Bitrate, _ = strconv.ParseInt(raw.Format.BitRate, 10, 64)

	for _, st := range raw.Streams {
		switch st.CodecType {
		case "video":
			if res.Video == nil {
				fps := parseFrameRate(st.AvgFrameRate)
				if fps <= 0 {
					fps = parseFrameRate(st.RFrameRate)
				}
				res.Video = &VideoInfo{
					Codec: st.CodecName, Width: st.Width, Height: st.Height,
					PixFmt: st.PixFmt, ColorTransfer: st.ColorTransfer, FPS: fps,
				}
			}
		case "audio":
			res.Audio = append(res.Audio, AudioInfo{
				Index: st.Index, Codec: st.CodecName, Channels: st.Channels,
				Language: st.Tags["language"], Title: st.Tags["title"],
			})
		case "subtitle":
			if isTextSubCodec(st.CodecName) {
				res.Subs = append(res.Subs, SubInfo{
					Index: st.Index, Codec: st.CodecName,
					Language: st.Tags["language"], Title: st.Tags["title"],
					Forced: st.Disposition["forced"] == 1,
				})
			}
		}
	}
	if res.Video == nil {
		return nil, domain.ErrNoVideo
	}
	return res, nil
}

func parseFrameRate(s string) float64 {
	num, den, ok := strings.Cut(s, "/")
	if !ok {
		f, _ := strconv.ParseFloat(s, 64)
		return f
	}
	n, err1 := strconv.ParseFloat(num, 64)
	d, err2 := strconv.ParseFloat(den, 64)
	if err1 != nil || err2 != nil || d == 0 {
		return 0
	}
	return n / d
}
