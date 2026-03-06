package usdx

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/lrstanley/go-ytdlp"
	"github.com/mahalde/usdx-exporter/system"
	"github.com/mahalde/usdx-exporter/youtube"
	"github.com/rs/zerolog/log"
)

const (
	trackName  = "%s.txt"
	videoName  = "%s.mp4"
	audioName  = "%s.m4a"
	youtubeURL = "https://www.youtube.com/watch?v=%s"
)

func SaveFilesToDisk(rootPath string, fileMap map[string][]byte) error {
	root, err := os.OpenRoot(rootPath)
	if err != nil {
		return err
	}
	for name, data := range fileMap {
		log.Info().Str("name", name).Msg("Saving file to disk")
		folderName := strings.Split(name, "/")[0]
		folderName = system.SanitizePath(folderName)
		err = system.MakePathInRoot(root, folderName)
		if err != nil {
			return err
		}

		name = system.SanitizePath(name)
		err = system.WriteFileInRoot(root, name, data)
		if err != nil {
			return err
		}
	}

	return nil
}

func SaveVideosToDisk(rootPath string, tracks []*USDBTrack, fileMap map[string][]byte) error {
	youtube.InitYTDL()
	root, err := os.OpenRoot(rootPath)
	if err != nil {
		return err
	}

	var wg sync.WaitGroup

	type job struct {
		index int
		track *USDBTrack
	}
	jobs := make(chan job, len(tracks))
	results := make(chan error, len(tracks))

	for i, track := range tracks {
		jobs <- job{i, track}
	}
	close(jobs)

	numWorkers := 4
	for w := 0; w < numWorkers; w++ {
		wg.Go(func() {
			for j := range jobs {
				err := processTrackVideo(root, rootPath, j.index, len(tracks), j.track, fileMap)
				results <- err
			}
		})
	}

	wg.Wait()
	close(results)

	for err := range results {
		if err != nil {
			log.Error().Msgf("Error processing video: %v", err)
		}
	}

	return nil
}

func processTrackVideo(root *os.Root, rootPath string, index, total int, track *USDBTrack, fileMap map[string][]byte) error {
	dl := youtube.NewDownloader()

	trackFileName := FormatTrackFilename(track.Artist, track.Title)
	sanitizedTrackFileName := system.SanitizePath(trackFileName)
	videoFileName := fmt.Sprintf(videoName, sanitizedTrackFileName)
	txtFileName := fmt.Sprintf(trackName, trackFileName)
	audioFileName := fmt.Sprintf(audioName, sanitizedTrackFileName)
	videoPath := fmt.Sprintf("%s/%s", sanitizedTrackFileName, videoFileName)
	fullVideoPath := filepath.Join(rootPath, videoPath)
	audioPath := fmt.Sprintf("%s/%s", sanitizedTrackFileName, audioFileName)
	fullAudioPath := filepath.Join(rootPath, audioPath)
	txtPath := fmt.Sprintf("%s/%s", sanitizedTrackFileName, system.SanitizePath(txtFileName))

	exists := false
	if system.ExistsInRoot(root, videoPath) {
		log.Info().Msgf("Video already exists, skipping %q", videoFileName)
		exists = true
	}

	usdbData := fileMap[fmt.Sprintf("%s/%s", trackFileName, txtFileName)]
	parsedTrack, err := ParseTrack(string(usdbData))
	if err != nil {
		return fmt.Errorf("parsing track file for %s: %w", trackFileName, err)
	}

	if parsedTrack.YouTubeID == "" {
		log.Warn().Msgf("No YouTube ID for track %q, skipping video download", trackFileName)
		return nil
	}

	if !exists {
		log.Info().Msgf("Downloading video %d/%d: %q", index+1, total, videoFileName)

		_, err = dl.Clone().
			Output(fullVideoPath).
			ProgressFunc(3*time.Second, func(update ytdlp.ProgressUpdate) {
				log.Info().Msgf("Download [%d/%d]\t[ETA: %s]\t[Duration: %s]\t[Percent: %.2f%%]\t%q",
					index+1, total,
					update.ETA().Truncate(time.Second).String(),
					update.Duration().Truncate(time.Second).String(),
					update.Percent(),
					trackFileName,
				)
			}).
			Run(context.Background(), fmt.Sprintf(youtubeURL, parsedTrack.YouTubeID))
		if err != nil {
			log.Warn().Msgf("downloading video for %s: %v", trackFileName, err)
			return nil
		}

		log.Info().Msgf("Finished downloading video %d/%d: %q", index+1, total, videoFileName)
		err = youtube.ExtractAudioFromVideo(fullVideoPath, fullAudioPath)
		if err != nil {
			return fmt.Errorf("extracting audio for %s: %w", trackFileName, err)
		}
	}

	err = OverwriteUSDBFile(root, usdbData, txtPath, audioFileName, videoFileName)
	if err != nil {
		return fmt.Errorf("overwriting USDB file for %s: %w", trackFileName, err)
	}

	return nil
}

func OverwriteUSDBFile(root *os.Root, usdbData []byte, txtPath, audioFileName, videoFileName string) error {
	lines := strings.Split(string(usdbData), "\n")
	for i, line := range lines {
		if strings.HasPrefix(line, string(audioKey)) || strings.HasPrefix(line, string(mp3Key)) {
			lines[i] = fmt.Sprintf("%s:%s", mp3Key, audioFileName)
		} else if strings.HasPrefix(line, string(videoKey)) {
			lines[i] = fmt.Sprintf("%s:%s", videoKey, videoFileName)
		}
	}
	updatedData := strings.Join(lines, "\n")

	err := system.WriteFileInRoot(root, txtPath, []byte(updatedData))
	if err != nil {
		return fmt.Errorf("overwriting USDB file %s: %w", txtPath, err)
	}

	return nil
}
