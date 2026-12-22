package update

import (
	"archive/tar"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// maxExtractedBinary bounds the bytes written from an update archive. The
// archive itself is already size-limited at download time; this also stops a
// small compressed archive from expanding without bound.
const maxExtractedBinary = 256 << 20

// extractBinary pulls exactly one regular file named binary out of a gzipped
// tarball. Other entries are ignored, and escaping paths, links and oversized
// entries are rejected before anything is written.
func extractBinary(archivePath, destDir, binary string) (string, error) {
	f, err := os.Open(archivePath)
	if err != nil {
		return "", err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return "", err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	dest := filepath.Join(destDir, binary)
	found := false
	for entries := 0; ; entries++ {
		if entries > 10000 {
			return "", fmt.Errorf("update archive has too many entries")
		}
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", err
		}
		name := filepath.Clean(hdr.Name)
		if filepath.IsAbs(name) || name == ".." || strings.HasPrefix(name, ".."+string(filepath.Separator)) {
			return "", fmt.Errorf("update archive entry escapes destination: %q", hdr.Name)
		}
		if filepath.Base(name) != binary {
			continue
		}
		if hdr.Typeflag != tar.TypeReg {
			return "", fmt.Errorf("update archive entry %q is not a regular file", hdr.Name)
		}
		if found {
			return "", fmt.Errorf("update archive contains multiple %s binaries", binary)
		}
		if hdr.Size < 0 || hdr.Size > maxExtractedBinary {
			return "", fmt.Errorf("update binary is too large (%d bytes)", hdr.Size)
		}
		out, err := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o755)
		if err != nil {
			return "", err
		}
		written, copyErr := io.CopyN(out, tr, hdr.Size)
		closeErr := out.Close()
		if copyErr != nil {
			os.Remove(dest)
			return "", copyErr
		}
		if closeErr != nil {
			os.Remove(dest)
			return "", closeErr
		}
		if written != hdr.Size {
			os.Remove(dest)
			return "", fmt.Errorf("update binary is truncated")
		}
		found = true
	}
	if !found {
		return "", fmt.Errorf("update archive does not contain %s", binary)
	}
	return dest, nil
}
