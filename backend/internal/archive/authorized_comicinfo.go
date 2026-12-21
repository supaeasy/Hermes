package archive

import (
	"hermes/internal/securefs"
)

func ReadAuthorizedComicInfo(
	source AuthorizedSource,
	size int64,
	modified int64,
) ([]byte, error) {
	root, err := securefs.OpenApprovedArchiveRoot(
		source.RootPath,
	)
	if err != nil {
		return nil, err
	}
	defer root.Close()

	file, err := root.OpenVerified(
		source.Path, size, modified, nil,
	)
	if err != nil {
		return nil, err
	}

	format, err := detectVerifiedFormat(file)
	if err != nil {
		file.Close()
		return nil, err
	}

	if format == "cbz" {
		reader, err := openBoundedZIPFile(file)
		if err != nil {
			return nil, err
		}
		defer reader.Close()

		return readCBZComicInfoReader(reader)
	}

	if format == "pdf" {
		file.Close()
		return nil, ErrComicInfoNotFound
	}

	info, err := file.Stat()
	file.Close()

	if err != nil {
		return nil, err
	}

	filesystem, err := securefs.NewVerifiedArchiveFilesystem(
		root, source.Path, info,
	)
	if err != nil {
		return nil, err
	}

	return readCBRComicInfoFilesystem(
		source.Path, filesystem,
	)
}
