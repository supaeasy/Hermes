package omnibus

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"testing"
	"time"
)

type fixtureOCRProvider struct {
	calls  []int
	failOn int
}

type fixtureRegionOCRProvider struct{ regions int }

func (p *fixtureRegionOCRProvider) Recognize(context.Context, OCRRequest) (OCRResult, error) {
	return OCRResult{Backend: "fixture", Text: "single"}, nil
}

func (p *fixtureRegionOCRProvider) RecognizeRegions(_ context.Context, requests []OCRRequest) (OCRResult, error) {
	p.regions += len(requests)
	return OCRResult{Backend: "fixture", Text: "left right", Confidence: .8}, nil
}

func (p *fixtureOCRProvider) Recognize(_ context.Context, request OCRRequest) (OCRResult, error) {
	p.calls = append(p.calls, request.Page)
	if request.Page == p.failOn {
		return OCRResult{}, errors.New("fixture worker failure")
	}
	return OCRResult{Backend: "fixture", Text: "Thor #" + string(rune('0'+request.Page)), Confidence: 0.8, Boxes: []OCRBox{{Text: "Thor", Confidence: 0.8}}}, nil
}

func TestOCRResumesPerCandidateAndRetainsFailures(t *testing.T) {
	var encoded bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 40, 60))
	for y := 0; y < 60; y++ {
		for x := 0; x < 40; x++ {
			img.Set(x, y, color.RGBA{R: 80, G: 20, B: 40, A: 255})
		}
	}
	if err := png.Encode(&encoded, img); err != nil {
		t.Fatal(err)
	}
	book := &fixtureBook{pages: [][]byte{encoded.Bytes(), encoded.Bytes(), encoded.Bytes()}}
	provider := &fixtureOCRProvider{failOn: 3}
	candidates := []Candidate{{Page: 1, Signals: []string{"adaptive_cover"}}, {Page: 3, Signals: []string{"footer_layout"}}}
	state, err := ScanOCR(context.Background(), book, nil, candidates, provider, func() bool { return len(provider.calls) > 0 }, 0)
	if err != ErrDeferred || state.Next != 1 || len(state.Observations) != 1 {
		t.Fatal("ocr did not checkpoint before the next candidate", err, state)
	}
	state, err = ScanOCR(context.Background(), book, state, candidates, provider, nil, 0)
	if err != nil || state.Status != "partial" || state.Failed != 1 || state.Next != 2 {
		t.Fatal("ocr failure was not recoverable", err, state)
	}
	selection := FuseOCR(Selection{Candidates: candidates}, state)
	if selection.OCRStatus != "partial" || selection.Candidates[0].OCRText == "" || selection.Candidates[1].OCRError == "" || selection.Candidates[1].Status != "" && selection.Candidates[1].Status != "review_required" {
		t.Fatal("ocr evidence was not fused conservatively", selection)
	}
}

func TestOCRUnavailableDoesNotOpenPages(t *testing.T) {
	book := &fixtureBook{pages: [][]byte{[]byte("unused")}}
	state, err := ScanOCR(context.Background(), book, nil, []Candidate{{Page: 1}}, nil, nil, 0)
	if err != nil || state.Status != "unavailable" || state.Next != 1 || len(book.opened) != 0 {
		t.Fatal("unavailable ocr affected normal scanning", err, state, book.opened)
	}
}

func TestV4CRegionProviderReceivesTwoUpperCrops(t *testing.T) {
	page := benchmarkPage(t)
	book := &fixtureBook{pages: [][]byte{page}}
	provider := &fixtureRegionOCRProvider{}
	state, err := ScanOCR(context.Background(), book, nil, []Candidate{{Page: 1, Signals: []string{"adaptive_cover"}}}, provider, nil, 0)
	if err != nil || state.Status != "complete" || provider.regions != 2 || state.Observations[0].Text != "left right" {
		t.Fatal("V4-C region dispatch was not preserved", err, state, provider.regions)
	}
}

func TestPersistentOCRLifecycleAndIdleRestart(t *testing.T) {
	if os.Getenv("HERMES_PERSISTENT_TEST_HELPER") == "1" {
		persistentTestHelper()
		os.Exit(0)
	}
	os.Setenv("HERMES_PERSISTENT_TEST_HELPER", "1")
	defer os.Unsetenv("HERMES_PERSISTENT_TEST_HELPER")
	provider := &persistentOCR{Binary: os.Args[0], Args: []string{"-test.run=TestPersistentOCRLifecycleAndIdleRestart"}, Timeout: time.Second, Idle: 20 * time.Millisecond, gate: make(chan struct{}, 1)}
	request := OCRRequest{Page: 1, Image: []byte("bounded-jpeg-fixture")}
	first, err := provider.Recognize(context.Background(), request)
	if err != nil || first.Backend != "persistent-test" {
		t.Fatal("persistent worker did not answer", first, err)
	}
	provider.mu.Lock()
	firstProcess := provider.cmd
	provider.mu.Unlock()
	second, err := provider.Recognize(context.Background(), request)
	if err != nil || second.Text != "ok" {
		t.Fatal("persistent worker did not reuse model process", second, err)
	}
	provider.mu.Lock()
	secondProcess := provider.cmd
	provider.mu.Unlock()
	if firstProcess != secondProcess {
		t.Fatal("persistent worker was recreated between warm requests")
	}
	time.Sleep(60 * time.Millisecond)
	provider.mu.Lock()
	idleStopped := provider.cmd == nil
	provider.mu.Unlock()
	if !idleStopped {
		t.Fatal("idle worker was not shut down")
	}
	if _, err := provider.Recognize(context.Background(), request); err != nil {
		t.Fatal("persistent worker did not recover after idle shutdown", err)
	}
	provider.mu.Lock()
	provider.stopLocked()
	provider.mu.Unlock()
}

func persistentTestHelper() {
	for {
		var header [4]byte
		if _, err := io.ReadFull(os.Stdin, header[:]); err != nil {
			return
		}
		payloadLength := int(header[0])<<24 | int(header[1])<<16 | int(header[2])<<8 | int(header[3])
		if payloadLength < 1 || payloadLength > MaxOCRPayload {
			return
		}
		payload := make([]byte, payloadLength)
		if _, err := io.ReadFull(os.Stdin, payload); err != nil {
			return
		}
		body := []byte(`{"backend":"persistent-test","text":"ok","confidence":0.9,"boxes":[]}`)
		response := []byte{byte(len(body) >> 24), byte(len(body) >> 16), byte(len(body) >> 8), byte(len(body))}
		response = append(response, body...)
		if _, err := os.Stdout.Write(response); err != nil {
			return
		}
	}
}
