package service

import (
	"regexp"
	"strings"
)

type releaseInfo struct {
	source string
	res    string
	codec  string
	group  string
	tokens map[string]bool
}

var (
	reRelSplit     = regexp.MustCompile(`[^a-z0-9]+`)
	reRelGroup     = regexp.MustCompile(`-\s*([a-z0-9]+)\s*(?:\.[a-z0-9]{2,4})?$`)
	reRelBracketed = regexp.MustCompile(`\[([a-z0-9]+)[^\]]*\]`)
)

var releaseStop = map[string]bool{
	"the": true, "and": true, "mkv": true, "srt": true, "sub": true, "subs": true,
	"mp4": true, "avi": true, "eng": true, "fre": true, "fra": true, "french": true,
}

func normalizeGroup(g string) string {
	switch g {
	case "yify":
		return "yts"
	}
	return g
}

func parseRelease(name string) releaseInfo {
	s := strings.ToLower(strings.TrimSpace(name))
	info := releaseInfo{tokens: map[string]bool{}}
	if m := reRelGroup.FindStringSubmatch(s); m != nil {
		info.group = normalizeGroup(m[1])
	}
	if info.group == "" {
		if m := reRelBracketed.FindStringSubmatch(s); m != nil {
			info.group = normalizeGroup(m[1])
		}
	}
	for _, t := range reRelSplit.Split(s, -1) {
		if t == "" {
			continue
		}
		switch t {
		case "bluray", "blu", "brrip", "bdrip", "bd", "remux":
			info.source = "bd"
		case "web", "webdl", "webrip":
			if info.source == "" {
				info.source = "web"
			}
		case "hdtv", "pdtv":
			if info.source == "" {
				info.source = "tv"
			}
		case "dvdrip", "dvd":
			if info.source == "" {
				info.source = "dvd"
			}
		case "cam", "hdcam", "ts", "telesync":
			if info.source == "" {
				info.source = "cam"
			}
		case "480p", "576p", "720p", "1080p", "2160p":
			info.res = t
		case "4k", "uhd":
			info.res = "2160p"
		case "x264", "h264", "avc":
			info.codec = "h264"
		case "x265", "h265", "hevc":
			info.codec = "h265"
		}
		if len(t) >= 3 && !releaseStop[t] {
			info.tokens[t] = true
		}
	}
	return info
}

func releaseSimilarity(a, b releaseInfo) float64 {
	s := 0.0
	if a.source != "" && a.source == b.source {
		s += 0.4
	}
	if a.group != "" && a.group == b.group {
		s += 0.25
	}
	if a.res != "" && a.res == b.res {
		s += 0.15
	}
	if a.codec != "" && a.codec == b.codec {
		s += 0.1
	}
	inter, union := 0, len(a.tokens)
	for t := range b.tokens {
		if a.tokens[t] {
			inter++
		} else {
			union++
		}
	}
	if union > 0 {
		s += 0.1 * float64(inter) / float64(union)
	}
	return s
}
