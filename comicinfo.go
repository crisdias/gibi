package main

import (
	"archive/zip"
	"encoding/xml"
	"io"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nwaples/rardecode/v2"
)

const maxComicInfoBytes = 1 << 20

func comicSeries(archivePath string) string {
	switch strings.ToLower(filepath.Ext(archivePath)) {
	case ".cbz":
		archive, err := zip.OpenReader(archivePath)
		if err != nil {
			return ""
		}
		defer archive.Close()

		for _, entry := range archive.File {
			if entry.FileInfo().IsDir() || !isComicInfo(entry.Name) {
				continue
			}
			if entry.UncompressedSize64 > maxComicInfoBytes {
				return ""
			}
			reader, err := entry.Open()
			if err != nil {
				return ""
			}
			defer reader.Close()
			return readComicSeries(reader)
		}
	case ".cbr":
		file, err := os.Open(archivePath)
		if err != nil {
			return ""
		}
		defer file.Close()

		archive, err := rardecode.NewReader(file)
		if err != nil {
			return ""
		}
		for {
			entry, err := archive.Next()
			if err != nil {
				return ""
			}
			if entry.IsDir || !isComicInfo(entry.Name) {
				continue
			}
			if !entry.UnKnownSize && entry.UnPackedSize > maxComicInfoBytes {
				return ""
			}
			return readComicSeries(archive)
		}
	}
	return ""
}

func isComicInfo(name string) bool {
	name = strings.ReplaceAll(name, "\\", "/")
	return strings.EqualFold(path.Base(name), "ComicInfo.xml")
}

func readComicSeries(reader io.Reader) string {
	data, err := io.ReadAll(io.LimitReader(reader, maxComicInfoBytes+1))
	if err != nil || len(data) > maxComicInfoBytes {
		return ""
	}
	var info struct {
		XMLName xml.Name `xml:"ComicInfo"`
		Series  string   `xml:"Series"`
		Volume  string   `xml:"Volume"`
	}
	if err := xml.Unmarshal(data, &info); err != nil {
		return ""
	}
	series := strings.TrimSpace(info.Series)
	if series == "" {
		return ""
	}
	volume := strings.TrimSpace(info.Volume)
	year, err := strconv.Atoi(volume)
	if err == nil && len(volume) == 4 && year >= 1000 && year <= 2999 {
		suffix := " (" + volume + ")"
		if !strings.HasSuffix(series, suffix) {
			series += suffix
		}
	}
	return series
}
