package uispec

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
)

// FS is how the UI reads its assets (themes, fonts, images): by project
// relative slash paths, with a size limit. The runtime's project folder
// implements it (without following links out of the project); an embedded
// archive of an exported game implements it with FromIOFS. The UI code never
// touches the operating system directly.
type FS interface {
	// ReadFile returns the whole file, or an error if it is missing or larger
	// than max bytes.
	ReadFile(rel string, max int64) ([]byte, error)
}

type ioFS struct{ f fs.FS }

// FromIOFS adapts an io/fs.FS (an embed.FS, an fstest.MapFS, an unzipped
// archive) to FS.
func FromIOFS(f fs.FS) FS { return ioFS{f} }

func (a ioFS) ReadFile(rel string, max int64) ([]byte, error) {
	if !CleanRel(rel) {
		return nil, fmt.Errorf("bad path %q", rel)
	}
	fh, err := a.f.Open(rel)
	if err != nil {
		return nil, err
	}
	defer fh.Close()
	data, err := io.ReadAll(io.LimitReader(fh, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > max {
		return nil, errors.New("file is too large")
	}
	return data, nil
}
