package ingestion

import (
	"archive/zip"
	"fmt"
	"os"
)

func ParseDOCXFile(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if info.IsDir() {
		return "", fmt.Errorf("docx: path is a directory")
	}
	if info.Size() <= 0 {
		return "", fmt.Errorf("docx: empty input")
	}
	if info.Size() > DefaultMaxFileBytes {
		return "", fmt.Errorf("docx: file size %d exceeds limit %d", info.Size(), DefaultMaxFileBytes)
	}
	rc, err := zip.OpenReader(path)
	if err != nil {
		return "", fmt.Errorf("docx: invalid zip archive: %w", err)
	}
	defer rc.Close()
	return parseDOCXZipReader(&rc.Reader)
}
