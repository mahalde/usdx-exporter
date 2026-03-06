package usdx

import (
	"fmt"
	"regexp"
	"strings"
)

type trackMetadataKey string

const (
	artistKey trackMetadataKey = "#ARTIST"
	titleKey  trackMetadataKey = "#TITLE"
	mp3Key    trackMetadataKey = "#MP3"
	audioKey  trackMetadataKey = "#AUDIO"
	videoKey  trackMetadataKey = "#VIDEO"
)

var youTubeRegEx = regexp.MustCompile(`[va]=([a-zA-Z0-9_-]{11})`)

type Track struct {
	ID            string
	Artist        string
	Title         string
	AudioFilename string
	YouTubeID     string
}

func FormatTrackFilename(artist, title string) string {
	return fmt.Sprintf("%s - %s", artist, title)
}

func ParseTrack(file string) (*Track, error) {
	lines := strings.Split(file, "\n")
	track := &Track{}

	for _, line := range lines {
		if !strings.HasPrefix(line, "#") {
			continue
		}

		switch {
		case strings.HasPrefix(line, string(artistKey)):
			track.Artist = parseMetadata(line)
		case strings.HasPrefix(line, string(titleKey)):
			track.Title = parseMetadata(line)
		case strings.HasPrefix(line, string(mp3Key)), strings.HasPrefix(line, string(audioKey)):
			track.AudioFilename = parseMetadata(line)
		case strings.HasPrefix(line, string(videoKey)):
			track.YouTubeID = parseYouTubeID(line)
		}
	}

	return track, nil
}

func parseMetadata(line string) string {
	parts := strings.SplitN(line, ":", 2)
	return strings.TrimSpace(parts[1])
}

func parseYouTubeID(line string) string {
	data := parseMetadata(line)
	matches := youTubeRegEx.FindStringSubmatch(data)
	if len(matches) > 1 {
		return matches[1]
	}
	return ""
}
