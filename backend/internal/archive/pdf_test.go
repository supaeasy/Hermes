package archive

import (
	"errors"
	"image/jpeg"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

const twoPagePDF = `%PDF-1.4
1 0 obj<</Type/Catalog/Pages 2 0 R>>endobj
2 0 obj<</Type/Pages/Count 2/Kids[3 0 R 4 0 R]>>endobj
3 0 obj<</Type/Page/Parent 2 0 R/MediaBox[0 0 200 300]>>endobj
4 0 obj<</Type/Page/Parent 2 0 R/MediaBox[0 0 400 300]>>endobj
trailer<</Root 1 0 R>>
%%EOF
`

func TestPDF(t *testing.T) {
	if _, err := exec.LookPath("pdftoppm"); err != nil && os.Getenv("CI") == "" {
		t.Skip("poppler-utils not installed")
	}

	root := t.TempDir()
	t.Setenv("HERMES_ALLOWED_ROOTS", root)
	filename := filepath.Join(root, "comic.pdf")
	if err := os.WriteFile(filename, []byte(twoPagePDF), 0o600); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filename)
	if err != nil {
		t.Fatal(err)
	}
	source := AuthorizedSource{Path: filename, RootPath: root}

	book, err := OpenAuthorized(source, info.Size(), info.ModTime().UnixNano())
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close()

	if book.PageCount() != 2 {
		t.Fatalf("got %d pages", book.PageCount())
	}
	for index, want := range [][2]int{{2000, 3000}, {3000, 2250}} {
		page, err := book.OpenPage(index)
		if err != nil {
			t.Fatal(err)
		}
		size, err := jpeg.DecodeConfig(page)
		page.Close()
		if err != nil || size.Width != want[0] || size.Height != want[1] {
			t.Fatalf("page %d: %dx%d %v", index+1, size.Width, size.Height, err)
		}
	}
	if _, err = book.OpenPage(2); err == nil {
		t.Fatal("page after the end accepted")
	}

	if _, err = ReadAuthorizedComicInfo(source, info.Size(), info.ModTime().UnixNano()); !errors.Is(err, ErrComicInfoNotFound) {
		t.Fatalf("metadata: %v", err)
	}
}

func TestDamagedPDF(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "damaged.pdf")
	if err := os.WriteFile(filename, []byte("%PDF-1.4\nnothing"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(filename); err == nil {
		t.Fatal("damaged PDF accepted")
	}
}
