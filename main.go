package main

import (
	"os"
	"slices"
	"strings"

	"github.com/mahalde/usdx-exporter/config"
	"github.com/mahalde/usdx-exporter/spotify"
	"github.com/mahalde/usdx-exporter/system"
	"github.com/mahalde/usdx-exporter/usdx"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

func main() {
	initLogging()
	cfg, err := config.ParseConfig()
	if err != nil {
		log.Fatal().Err(err).Msg("parsing config")
	}

	log.Info().Msg("Parsing tracks from Spotify")
	tracks, err := spotify.ParseTracksFromSpotify(cfg)
	if err != nil {
		log.Fatal().Err(err).Msg("parsing tracks from Spotify")
	}

	sessionID, err := usdx.LoginToUSDB(cfg)
	if err != nil {
		log.Fatal().Err(err).Msg("logging into USDB")
	}

	usdbTracks := usdx.SearchForTracksOnUSDB(tracks, sessionID)
	log.Info().Msgf("Found %d tracks out of %d on USDB", len(usdbTracks), len(tracks))
	if len(usdbTracks) == 0 {
		log.Info().Msg("No tracks found on USDB, exiting")
		return
	}

	slices.SortFunc(usdbTracks, func(a, b *usdx.USDBTrack) int {
		return strings.Compare(a.ID, b.ID)
	})

	log.Info().Msg("Downloading USDB tracks")
	zipFile, err := usdx.DownloadUSDBTracks(usdbTracks, sessionID, cfg.UsdbUser)
	if err != nil {
		log.Fatal().Err(err).Msg("downloading USDB tracks")
	}

	log.Info().Msg("Unpacking zip file")
	files, err := system.UnpackZip(zipFile)
	if err != nil {
		log.Fatal().Err(err).Msg("unpacking zip")
	}

	err = system.MakePath(cfg.RootDir)
	if err != nil {
		log.Fatal().Err(err).Msg("creating root path")
	}

	err = usdx.SaveFilesToDisk(cfg.RootDir, files)
	if err != nil {
		log.Fatal().Err(err).Msg("saving files to disk")
	}

	err = usdx.SaveVideosToDisk(cfg.RootDir, usdbTracks, files)
	if err != nil {
		log.Fatal().Err(err).Msg("saving videos to disk")
	}
}

func initLogging() {
	log.Logger = log.Output(zerolog.ConsoleWriter{Out: os.Stderr})
}
