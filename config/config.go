package config

import (
	"errors"
	"flag"
	"regexp"
)

var (
	spotifyPlaylistRegExp = regexp.MustCompile(`https://open\.spotify\.com/playlist/([a-zA-Z0-9]+)`)
	spotifyAlbumRegExp    = regexp.MustCompile(`https://open\.spotify\.com/(?:intl-de/)?album/([a-zA-Z0-9]+)`)
	spotifyTrackRegExp    = regexp.MustCompile(`https://open\.spotify\.com/(?:intl-de/)track/([a-zA-Z0-9]+)`)
	spotifyArtistRegExp   = regexp.MustCompile(`https://open\.spotify\.com/(?:intl-de/)?artist/([a-zA-Z0-9]+)`)
)

type Config struct {
	RootDir string

	UsdbUser string
	UsdbPass string

	SpotifyClientID     string
	SpotifyClientSecret string
	SpotifyPlaylistID   string
	SpotifyAlbumID      string
	SpotifyTrackID      string
	SpotifyArtistID     string
}

func ParseConfig() (*Config, error) {
	rootDir := flag.String("rootDir", ".", "Root directory for karaoke files")
	usdbUser := flag.String("usdbUser", "", "USDB username")
	usdbPass := flag.String("usdbPass", "", "USDB password")

	spotifyClientID := flag.String("spotifyClientID", "", "Spotify Client ID")
	spotifyClientSecret := flag.String("spotifyClientSecret", "", "Spotify Client Secret")
	spotifyURL := flag.String("spotifyURL", "", "Spotify URL")

	flag.Parse()

	if *usdbUser == "" || *usdbPass == "" {
		return nil, errors.New("a USDB username and password are required")
	}

	if *spotifyClientID == "" || *spotifyClientSecret == "" {
		return nil, errors.New("a Spotify Client ID and Client Secret are required")
	}

	if *spotifyURL == "" {
		return nil, errors.New("a Spotify Playlist URL is required")
	}

	config := &Config{
		RootDir:             *rootDir,
		UsdbUser:            *usdbUser,
		UsdbPass:            *usdbPass,
		SpotifyClientID:     *spotifyClientID,
		SpotifyClientSecret: *spotifyClientSecret,
	}

	switch {
	case spotifyAlbumRegExp.MatchString(*spotifyURL):
		matches := spotifyAlbumRegExp.FindStringSubmatch(*spotifyURL)
		if len(matches) < 2 {
			return nil, errors.New("failed to extract album ID from URL")
		}
		config.SpotifyAlbumID = matches[1]
	case spotifyTrackRegExp.MatchString(*spotifyURL):
		matches := spotifyTrackRegExp.FindStringSubmatch(*spotifyURL)
		if len(matches) < 2 {
			return nil, errors.New("failed to extract track ID from URL")
		}
		config.SpotifyTrackID = matches[1]
	case spotifyPlaylistRegExp.MatchString(*spotifyURL):
		matches := spotifyPlaylistRegExp.FindStringSubmatch(*spotifyURL)
		if len(matches) < 2 {
			return nil, errors.New("failed to extract playlist ID from URL")
		}
		config.SpotifyPlaylistID = matches[1]
	case spotifyArtistRegExp.MatchString(*spotifyURL):
		matches := spotifyArtistRegExp.FindStringSubmatch(*spotifyURL)
		if len(matches) < 2 {
			return nil, errors.New("failed to extract artist ID from URL")
		}
		config.SpotifyArtistID = matches[1]
	default:
		return nil, errors.New("invalid Spotify URL format")
	}

	return config, nil
}
