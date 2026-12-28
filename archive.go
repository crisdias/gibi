package main

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/nwaples/rardecode/v2"
)

const maxPageBytes = 32 << 20

func listPages(archivePath string) ([]string, error) {
	var pages []string
	err := visitPages(archivePath, func(name string, _ func() ([]byte, error)) (bool, error) {
		pages = append(pages, name)
		return false, nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(pages, func(i, j int) bool {
		return naturalPageLess(pages[i], pages[j])
	})
	return pages, nil
}

func readPage(archivePath, name string) ([]byte, error) {
	var page []byte
	found := false
	err := visitPages(archivePath, func(entryName string, read func() ([]byte, error)) (bool, error) {
		if entryName != name {
			return false, nil
		}
		found = true
		var err error
		page, err = read()
		return true, err
	})
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, fmt.Errorf("%q: página %q: %w", archivePath, name, os.ErrNotExist)
	}
	return page, nil
}

// The reader provided to visit is valid only until visit returns.
func visitPages(archivePath string, visit func(string, func() ([]byte, error)) (bool, error)) error {
	switch strings.ToLower(filepath.Ext(archivePath)) {
	case ".cbz":
		archive, err := zip.OpenReader(archivePath)
		if err != nil {
			return err
		}
		defer archive.Close()

		for _, entry := range archive.File {
			if entry.FileInfo().IsDir() || !isPage(entry.Name) {
				continue
			}
			stop, err := visit(entry.Name, func() ([]byte, error) {
				if entry.UncompressedSize64 > maxPageBytes {
					return nil, pageTooLarge(entry.Name)
				}
				reader, err := entry.Open()
				if err != nil {
					return nil, err
				}
				defer reader.Close()
				return readSizedPage(reader, entry.Name, int(entry.UncompressedSize64))
			})
			if stop || err != nil {
				return err
			}
		}
	case ".cbr":
		file, err := os.Open(archivePath)
		if err != nil {
			return err
		}
		defer file.Close()

		archive, err := rardecode.NewReader(file)
		if err != nil {
			return err
		}
		for {
			entry, err := archive.Next()
			if errors.Is(err, io.EOF) {
				return nil
			}
			if err != nil {
				return err
			}
			if entry.IsDir || !isPage(entry.Name) {
				continue
			}
			stop, err := visit(entry.Name, func() ([]byte, error) {
				if !entry.UnKnownSize && entry.UnPackedSize > maxPageBytes {
					return nil, pageTooLarge(entry.Name)
				}
				if !entry.UnKnownSize && entry.UnPackedSize >= 0 {
					return readSizedPage(archive, entry.Name, int(entry.UnPackedSize))
				}
				return readLimitedPage(archive, entry.Name)
			})
			if stop || err != nil {
				return err
			}
		}
	default:
		return fmt.Errorf("formato de quadrinho desconhecido: %q", archivePath)
	}
	return nil
}

func isPage(name string) bool {
	name = strings.ReplaceAll(name, "\\", "/")
	switch strings.ToLower(path.Ext(name)) {
	case ".jpg", ".jpeg", ".png", ".webp", ".gif", ".avif", ".bmp":
	default:
		return false
	}
	for _, component := range strings.Split(name, "/") {
		if component == "__MACOSX" || (component != "." && strings.HasPrefix(component, ".")) {
			return false
		}
	}
	return true
}

func readLimitedPage(reader io.Reader, name string) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(reader, maxPageBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxPageBytes {
		return nil, pageTooLarge(name)
	}
	return data, nil
}

func pageTooLarge(name string) error {
	return fmt.Errorf("página %q excede o limite de 32 MiB", name)
}

func naturalPageLess(first, second string) bool {
	a, b := strings.ToLower(first), strings.ToLower(second)
	for len(a) > 0 && len(b) > 0 {
		if isDigit(a[0]) && isDigit(b[0]) {
			i, j := digitRun(a), digitRun(b)
			numberA, numberB := strings.TrimLeft(a[:i], "0"), strings.TrimLeft(b[:j], "0")
			if len(numberA) != len(numberB) {
				return len(numberA) < len(numberB)
			}
			if numberA != numberB {
				return numberA < numberB
			}
			a, b = a[i:], b[j:]
			continue
		}
		if a[0] != b[0] {
			return a[0] < b[0]
		}
		a, b = a[1:], b[1:]
	}
	if len(a) != len(b) {
		return len(a) < len(b)
	}
	return first < second
}

func digitRun(name string) int {
	end := 0
	for end < len(name) && isDigit(name[end]) {
		end++
	}
	return end
}

func isDigit(b byte) bool {
	return b >= '0' && b <= '9'
}

func readSizedPage(r io.Reader, name string, size int) ([]byte, error) {
	if size < 0 || size > maxPageBytes {
		return nil, pageTooLarge(name)
	}
	data := make([]byte, size)
	if _, err := io.ReadFull(r, data); err != nil {
		return nil, err
	}
	var extra [1]byte
	if n, err := io.ReadFull(r, extra[:]); n != 0 || err != io.EOF {
		return nil, fmt.Errorf("falha ao validar %s: %v", name, err)
	}
	return data, nil
}
