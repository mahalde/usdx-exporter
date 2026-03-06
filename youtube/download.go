package youtube

import (
	"context"

	"github.com/lrstanley/go-ytdlp"
	ffmpeg "github.com/u2takey/ffmpeg-go"
)

func InitYTDL() {
	ytdlp.MustInstall(context.Background(), nil)
}

func NewDownloader() *ytdlp.Command {
	return ytdlp.New().FormatSort("ext,res:720")
}

func ExtractAudioFromVideo(videoPath string, outputPath string) error {
	return ffmpeg.Input(videoPath, ffmpeg.KwArgs{"hide_banner": "", "loglevel": "error"}).
		Output(outputPath, ffmpeg.KwArgs{"vn": "", "c:a": "copy"}).
		OverWriteOutput().
		ErrorToStdOut().
		Run()
}
