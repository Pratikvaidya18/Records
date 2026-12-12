package formtsourceoutput

import (
	"context"
	"encoding/json"
	"os"
	"sync"
)

// This fake proves service lifecycle behavior only. Native/content checks use
// the separately pinned real worker and actual main-package Provider.
type fakeProvider struct {
	mu       sync.Mutex
	err      error
	epoch    int
	purposes []string
	gate     chan struct{}
	entered  chan struct{}
}

func testCapture(client string) CapturedSource {
	b, e := os.ReadFile("testdata/synthetic-source/source_envelope.json")
	if e != nil {
		panic(e)
	}
	var x struct {
		Pins struct {
			ReviewID     string `json:"review_id"`
			ReviewDigest string `json:"review_digest"`
		} `json:"pins"`
	}
	if json.Unmarshal(b, &x) != nil {
		panic("fixture envelope")
	}
	c, e := NewCapturedSource(SourceRef{client, x.Pins.ReviewID, x.Pins.ReviewDigest}, b, "test-currentness-v1")
	if e != nil {
		panic(e)
	}
	return c
}
func (p *fakeProvider) Capture(ctx context.Context, ref SourceRef) (CapturedSource, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if e := ctx.Err(); e != nil {
		return CapturedSource{}, e
	}
	if p.err != nil {
		return CapturedSource{}, p.err
	}
	c := testCapture(ref.ClientID)
	if c.SourceRef() != ref || p.epoch != 0 {
		return CapturedSource{}, ErrStaleSource
	}
	return c, nil
}
func (p *fakeProvider) WithCurrent(ctx context.Context, c CapturedSource, purpose string, fn func(context.Context) error) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.purposes = append(p.purposes, purpose)
	if p.entered != nil {
		select {
		case p.entered <- struct{}{}:
		default:
		}
	}
	if p.gate != nil {
		select {
		case <-p.gate:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	if e := ctx.Err(); e != nil {
		return e
	}
	if p.err != nil {
		return p.err
	}
	if p.epoch != 0 || testCapture(c.SourceRef().ClientID).EnvelopeSHA256() != c.EnvelopeSHA256() {
		return ErrStaleSource
	}
	if !ValidPurpose(purpose) {
		return ErrUnsupportedSource
	}
	return fn(ctx)
}
