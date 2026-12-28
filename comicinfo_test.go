package main

import (
	"archive/zip"
	"encoding/binary"
	"hash/crc32"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestComicSeriesCBZ(t *testing.T) {
	tests := []struct {
		name  string
		entry string
		xml   string
		want  string
	}{
		{"volume year", "quadrinho/cOmIcInFo.XmL", "<ComicInfo><Series> Atlas &amp; Cia </Series><Volume> 2024 </Volume></ComicInfo>", "Atlas & Cia (2024)"},
		{"ordinal volume", "ComicInfo.xml", "<ComicInfo><Series>Atlas</Series><Volume>2</Volume></ComicInfo>", "Atlas"},
		{"existing year", "ComicInfo.xml", "<ComicInfo><Series>Atlas (2024)</Series><Volume>2024</Volume></ComicInfo>", "Atlas (2024)"},
		{"missing file", "page.png", "<ComicInfo><Series>Atlas</Series></ComicInfo>", ""},
		{"missing series", "ComicInfo.xml", "<ComicInfo><Title>Atlas</Title></ComicInfo>", ""},
		{"wrong root", "ComicInfo.xml", "<Metadata><Series>Atlas</Series></Metadata>", ""},
		{"malformed XML", "ComicInfo.xml", "<ComicInfo><Series>Atlas</Series>", ""},
		{"oversized XML", "ComicInfo.xml", "<ComicInfo><Series>Atlas</Series>" + strings.Repeat(" ", maxComicInfoBytes) + "</ComicInfo>", ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			archivePath := filepath.Join(t.TempDir(), "fixture.cbz")
			file, err := os.Create(archivePath)
			if err != nil {
				t.Fatal(err)
			}
			defer file.Close()
			archive := zip.NewWriter(file)
			entry, err := archive.Create(test.entry)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := entry.Write([]byte(test.xml)); err != nil {
				t.Fatal(err)
			}
			if err := archive.Close(); err != nil {
				t.Fatal(err)
			}
			if got := comicSeries(archivePath); got != test.want {
				t.Errorf("comicSeries() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestComicSeriesCBR(t *testing.T) {
	const name = "pages\\ComicInfo.xml"
	const metadata = "<ComicInfo><Series>Atlas</Series><Volume>2024</Volume></ComicInfo>"
	archive := []byte("Rar!\x1a\x07\x00")
	archive = appendRARBlock(archive, 0x73, 0, make([]byte, 6))
	var fileHeader []byte
	fileHeader = binary.LittleEndian.AppendUint32(fileHeader, uint32(len(metadata)))
	fileHeader = binary.LittleEndian.AppendUint32(fileHeader, uint32(len(metadata)))
	fileHeader = append(fileHeader, 3) // Unix host OS
	fileHeader = binary.LittleEndian.AppendUint32(fileHeader, crc32.ChecksumIEEE([]byte(metadata)))
	fileHeader = binary.LittleEndian.AppendUint32(fileHeader, 0) // DOS timestamp
	fileHeader = append(fileHeader, 20, 0x30)                    // decoder version and store method
	fileHeader = binary.LittleEndian.AppendUint16(fileHeader, uint16(len(name)))
	fileHeader = binary.LittleEndian.AppendUint32(fileHeader, 0o100644)
	fileHeader = append(fileHeader, name...)
	archive = appendRARBlock(archive, 0x74, 0x8000, fileHeader)
	archive = append(archive, metadata...)
	archive = appendRARBlock(archive, 0x7b, 0, nil)

	archivePath := filepath.Join(t.TempDir(), "fixture.CBR")
	if err := os.WriteFile(archivePath, archive, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := comicSeries(archivePath); got != "Atlas (2024)" {
		t.Errorf("comicSeries() = %q, want Atlas (2024)", got)
	}
}

// appendRARBlock writes a RAR 4 header for the uncompressed test archive.
func appendRARBlock(archive []byte, kind byte, flags uint16, fields []byte) []byte {
	header := []byte{kind}
	header = binary.LittleEndian.AppendUint16(header, flags)
	header = binary.LittleEndian.AppendUint16(header, uint16(7+len(fields)))
	header = append(header, fields...)
	archive = binary.LittleEndian.AppendUint16(archive, uint16(crc32.ChecksumIEEE(header)))
	return append(archive, header...)
}
