package omnibus

import (
	"bytes"
	"context"
	"hermes/internal/archive"
	"image"
	"io"
)

type parallelPageResult struct {
	feature Features
	skipped bool
	err     error
}

func extractParallelPage(
	ctx context.Context,
	book archive.Book,
	page int,
) parallelPageResult {
	if err := ctx.Err(); err != nil {
		return parallelPageResult{err: err}
	}

	stream, err := book.OpenPage(page - 1)

	if err != nil {
		return parallelPageResult{err: err}
	}

	data, readErr := io.ReadAll(
		io.LimitReader(stream, MaxImageBytes+1),
	)

	closeErr := stream.Close()

	if readErr != nil {
		return parallelPageResult{err: readErr}
	}

	if closeErr != nil {
		return parallelPageResult{err: closeErr}
	}

	if len(data) > MaxImageBytes {
		return parallelPageResult{skipped: true}
	}

	config, _, err := image.DecodeConfig(
		bytes.NewReader(data),
	)

	if err != nil ||
		config.Width < 1 ||
		config.Height < 1 ||
		int64(config.Width)*int64(config.Height) > MaxImagePixels {
		return parallelPageResult{skipped: true}
	}

	if err := ctx.Err(); err != nil {
		return parallelPageResult{err: err}
	}

	decoded, _, err := image.Decode(
		bytes.NewReader(data),
	)

	if err != nil {
		return parallelPageResult{skipped: true}
	}

	return parallelPageResult{
		feature: Extract(decoded, page, 0),
	}
}
