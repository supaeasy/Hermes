package archive

import (
	"fmt"
	"os"
	"sync"

	"hermes/internal/securefs"
)

// securedArchive owns both the archive reader and its
// restricted filesystem lifetime.
type AuthorizedSource struct {
	Path      string
	RootPath  string
	LibraryID string
}

type securedArchive struct {
	source   AuthorizedSource
	identity os.FileInfo

	Book
	root     *securefs.SecureArchiveRoot
	once     sync.Once
	closeErr error
}

func (b *securedArchive) Close() error {
	b.once.Do(func() {
		b.closeErr = b.Book.Close()

		if err := b.root.Close(); b.closeErr == nil {
			b.closeErr = err
		}
	})

	return b.closeErr
}

// OpenAuthorized opens an archive through its approved
// library root and validates the actual opened file.
func OpenAuthorized(
	source AuthorizedSource,
	size int64,
	modified int64,
) (Book, error) {
	root, err := securefs.OpenApprovedArchiveRoot(
		source.RootPath,
	)
	if err != nil {
		return nil, err
	}

	success := false

	defer func() {
		if !success {
			root.Close()
		}
	}()

	file, err := root.OpenVerified(
		source.Path,
		size,
		modified,
		nil,
	)
	if err != nil {
		return nil, err
	}

	info, err := file.Stat()
	if err != nil {
		file.Close()
		return nil, err
	}

	format, err := detectVerifiedFormat(file)

	if err != nil {
		file.Close()
		return nil, err
	}

	var book Book

	switch format {
	case "cbz":
		book, err = OpenCBZFile(file)

	case "pdf":
		book, err = OpenPDFFile(file)

	case "cbr":
		file.Close()

		filesystem, fsErr :=
			securefs.NewVerifiedArchiveFilesystem(
				root,
				source.Path,
				info,
			)

		if fsErr != nil {
			return nil, fsErr
		}

		book, err = OpenCBRWithFilesystem(
			source.Path,
			filesystem,
		)

	default:
		file.Close()
		return nil, fmt.Errorf("unsupported archive format")
	}

	if err != nil {
		return nil, err
	}

	success = true

	return &securedArchive{
		source:   source,
		identity: info,

		Book: book,
		root: root,
	}, nil
}

// IsSolid preserves solid archive detection through
// the secure archive wrapper.
func (b *securedArchive) IsSolid() bool {
	if solid, ok := b.Book.(interface{ IsSolid() bool }); ok {
		return solid.IsSolid()
	}

	return false
}

// ValidateCachedIdentity verifies the current authorized
// source without rebuilding its archive index.
// The caller must retain an active cache reference.
func ValidateCachedIdentity(book Book) error {
	secured, ok := book.(*securedArchive)
	if !ok {
		return fmt.Errorf("archive lacks verified identity")
	}

	root, err := securefs.OpenApprovedArchiveRoot(
		secured.source.RootPath,
	)
	if err != nil {
		return err
	}
	defer root.Close()

	file, err := root.OpenVerified(
		secured.source.Path,
		secured.identity.Size(),
		secured.identity.ModTime().UnixNano(),
		secured.identity,
	)
	if err != nil {
		return err
	}

	return file.Close()
}
