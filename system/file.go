package system

import (
	"archive/zip"
	"bytes"
	"fmt"
	"os"
	"strings"
)

func UnpackZip(zipFile []byte) (fileMap map[string][]byte, err error) {
	reader := bytes.NewReader(zipFile)
	zipReader, err := zip.NewReader(reader, int64(len(zipFile)))
	if err != nil {
		return nil, fmt.Errorf("unzipped zip file: %w", err)
	}
	fileMap = make(map[string][]byte)
	for _, file := range zipReader.File {
		data, err := getContent(file)
		if err != nil {
			return nil, err
		}

		fileMap[file.Name] = data
	}

	return fileMap, nil
}

func MakePath(path string) error {
	err := os.MkdirAll(path, 0755)
	if os.IsExist(err) {
		return nil
	}
	return err
}

func MakePathInRoot(root *os.Root, path string) error {
	err := root.MkdirAll(path, 0755)
	if os.IsExist(err) {
		return nil
	}
	return err
}

func WriteFileInRoot(root *os.Root, filePath string, data []byte) error {
	f, err := root.Create(filePath)
	if err != nil {
		return fmt.Errorf("creating file %s: %w", filePath, err)
	}
	defer f.Close()

	_, err = f.Write(data)
	if err != nil {
		return fmt.Errorf("writing to file %s: %w", filePath, err)
	}

	return nil
}

func ExistsInRoot(root *os.Root, path string) bool {
	_, err := root.Stat(path)
	return err == nil
}

func SanitizePath(path string) string {
	path = strings.ReplaceAll(path, "&", "und")
	return path
}

func getContent(f *zip.File) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, fmt.Errorf("opening file %s from zip: %w", f.Name, err)
	}
	defer rc.Close()

	var buf bytes.Buffer
	_, err = buf.ReadFrom(rc)
	if err != nil {
		return nil, fmt.Errorf("reading file %s from zip: %w", f.Name, err)
	}

	return buf.Bytes(), nil
}
