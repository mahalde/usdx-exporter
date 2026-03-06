package spotify

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/mahalde/usdx-exporter/config"
	"github.com/zmb3/spotify/v2"
	spotifyauth "github.com/zmb3/spotify/v2/auth"
	"golang.org/x/oauth2/clientcredentials"
)

var nameSanitizerRegExp = regexp.MustCompile(` - .+| \(.+\)`)

type Track struct {
	Name    string
	Artists []string
}

func (s Track) String() string {
	return fmt.Sprintf("%s - %s", strings.Join(s.Artists, ", "), s.Name)
}

func ParseTracksFromSpotify(cfg *config.Config) ([]Track, error) {
	client, err := loginToSpotify(cfg)
	if err != nil {
		return nil, fmt.Errorf("failed to login to Spotify: %w", err)
	}

	var tracks []Track

	if cfg.SpotifyPlaylistID != "" {
		playlistItems, err := fetchPlaylistSongsFromSpotify(client, cfg.SpotifyPlaylistID)
		if err != nil {
			return nil, fmt.Errorf("failed to fetch songs from Spotify: %w", err)
		}

		tracks = append(tracks, mapPlaylistItems(playlistItems)...)
	}

	if cfg.SpotifyAlbumID != "" {
		albumTracks, err := fetchAlbumSongsFromSpotify(client, cfg.SpotifyAlbumID)
		if err != nil {
			return nil, fmt.Errorf("failed to fetch songs from Spotify: %w", err)
		}

		tracks = append(tracks, mapTracks(albumTracks)...)
	}

	if cfg.SpotifyTrackID != "" {
		track, err := fetchTrackFromSpotify(client, cfg.SpotifyTrackID)
		if err != nil {
			return nil, fmt.Errorf("failed to fetch songs from Spotify: %w", err)
		}

		tracks = append(tracks, mapTracks([]spotify.SimpleTrack{track})...)
	}

	if cfg.SpotifyArtistID != "" {
		artistTracks, err := fetchArtistTopTracksFromSpotify(client, cfg.SpotifyArtistID)
		if err != nil {
			return nil, fmt.Errorf("failed to fetch songs from Spotify: %w", err)
		}

		tracks = append(tracks, mapTracks(artistTracks)...)
	}

	return tracks, nil
}

func loginToSpotify(cfg *config.Config) (client *spotify.Client, err error) {
	credentialConfig := &clientcredentials.Config{
		ClientID:     cfg.SpotifyClientID,
		ClientSecret: cfg.SpotifyClientSecret,
		TokenURL:     spotifyauth.TokenURL,
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	token, err := credentialConfig.Token(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get Spotify token: %w", err)
	}

	httpClient := spotifyauth.New().Client(context.Background(), token)
	client = spotify.New(httpClient)

	return
}

func fetchPlaylistSongsFromSpotify(client *spotify.Client, playlistID string) ([]spotify.PlaylistItem, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	var playlistItems []spotify.PlaylistItem

	for offset, limit := 0, 50; ; offset += limit {
		playlistPage, err := client.GetPlaylistItems(
			ctx,
			spotify.ID(playlistID),
			spotify.Fields("items(track(name,type,artists(name)))"),
			spotify.Offset(offset),
			spotify.Limit(limit),
			spotify.AdditionalTypes(spotify.TrackAdditionalType),
		)
		if err != nil {
			return nil, fmt.Errorf("failed to get Spotify playlist: %w", err)
		}
		if len(playlistPage.Items) == 0 {
			break
		}
		playlistItems = append(playlistItems, playlistPage.Items...)
	}

	return playlistItems, nil
}

func fetchAlbumSongsFromSpotify(client *spotify.Client, albumID string) ([]spotify.SimpleTrack, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	var albumTracks []spotify.SimpleTrack

	for offset, limit := 0, 50; ; offset += limit {
		albumPage, err := client.GetAlbumTracks(
			ctx,
			spotify.ID(albumID),
			spotify.Offset(offset),
			spotify.Limit(limit),
		)
		if err != nil {
			return nil, fmt.Errorf("failed to get Spotify album: %w", err)
		}
		if len(albumPage.Tracks) == 0 {
			break
		}
		albumTracks = append(albumTracks, albumPage.Tracks...)
	}

	return albumTracks, nil
}

func fetchTrackFromSpotify(client *spotify.Client, trackID string) (spotify.SimpleTrack, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	track, err := client.GetTrack(ctx, spotify.ID(trackID))
	if err != nil {
		return spotify.SimpleTrack{}, fmt.Errorf("failed to get Spotify track: %w", err)
	}

	return track.SimpleTrack, nil
}

func fetchArtistTopTracksFromSpotify(client *spotify.Client, artistID string) ([]spotify.SimpleTrack, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	tracks, err := client.GetArtistsTopTracks(ctx, spotify.ID(artistID), spotify.CountryGermany)
	if err != nil {
		return nil, fmt.Errorf("failed to get Spotify artist top tracks: %w", err)
	}

	var simpleTracks []spotify.SimpleTrack
	for _, track := range tracks {
		simpleTracks = append(simpleTracks, track.SimpleTrack)
	}

	return simpleTracks, nil
}

func mapPlaylistItems(items []spotify.PlaylistItem) []Track {
	trackSet := make(map[string]Track)
	for _, item := range items {
		name := nameSanitizerRegExp.ReplaceAllString(item.Track.Track.Name, "")
		name = strings.ReplaceAll(name, "'", "’")
		track := Track{
			Name:    name,
			Artists: make([]string, len(item.Track.Track.Artists)),
		}
		for i, artist := range item.Track.Track.Artists {
			artistName := nameSanitizerRegExp.ReplaceAllString(artist.Name, "")
			track.Artists[i] = artistName
		}
		slices.Sort(track.Artists)
		trackSet[track.String()] = track
	}

	var tracks []Track
	for _, track := range trackSet {
		tracks = append(tracks, track)
	}

	return tracks
}

func mapTracks(items []spotify.SimpleTrack) []Track {
	trackSet := make(map[string]Track)
	for _, item := range items {
		name := nameSanitizerRegExp.ReplaceAllString(item.Name, "")
		name = strings.ReplaceAll(name, "'", "’")
		track := Track{
			Name:    name,
			Artists: make([]string, len(item.Artists)),
		}
		for i, artist := range item.Artists {
			artistName := nameSanitizerRegExp.ReplaceAllString(artist.Name, "")
			track.Artists[i] = artistName
		}
		slices.Sort(track.Artists)
		trackSet[track.String()] = track
	}

	var tracks []Track
	for _, track := range trackSet {
		tracks = append(tracks, track)
	}

	return tracks
}
