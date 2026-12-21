package pkgbuild

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"time"
)

type tarFile struct {
	Name string
	Data []byte
	Mode int64
}

// tarGz writes files as a gzipped tarball.
func tarGz(files []tarFile) ([]byte, error) {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	if err := tarInto(gz, files); err != nil {
		return nil, err
	}
	if err := gz.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// tarTo writes files as a plain tarball to dest.
func tarTo(dest string, files []tarFile) error {
	f, err := os.Create(dest)
	if err != nil {
		return err
	}
	if err := tarInto(f, files); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func tarInto(w io.Writer, files []tarFile) error {
	tw := tar.NewWriter(w)
	for _, fl := range files {
		hdr := &tar.Header{
			Name: fl.Name, Mode: fl.Mode, Size: int64(len(fl.Data)),
			ModTime: time.Unix(0, 0), Typeflag: tar.TypeReg,
		}
		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}
		if _, err := tw.Write(fl.Data); err != nil {
			return err
		}
	}
	return tw.Close()
}
