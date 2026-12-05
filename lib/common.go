package lib

import (
	"context"
	"io"
)

func GetRemoteURLContent(url string) ([]byte, error) {
	reader, err := GetRemoteURLReader(url)
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	return io.ReadAll(reader)
}

// GetRemoteURLReader returns a complete, retried download. Callers must close
// the reader to release and remove its temporary backing file.
func GetRemoteURLReader(url string) (io.ReadCloser, error) {
	return defaultRemoteDownloader.get(context.Background(), url)
}

func GetIgnoreIPType(onlyIPType IPType) IgnoreIPOption {
	switch onlyIPType {
	case IPv4:
		return IgnoreIPv6
	case IPv6:
		return IgnoreIPv4
	}

	return nil
}
