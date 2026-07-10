package imageproc

import (
	"image"
	"image/color"
	"testing"

	"github.com/luan-louzada/aws-go-image-resizer/internal/job"
)

func TestResizeDimensions(t *testing.T) {
	t.Parallel()

	source := image.NewNRGBA(image.Rect(0, 0, 1600, 900))
	for y := range 900 {
		for x := range 1600 {
			source.Set(x, y, color.NRGBA{R: 20, G: 80, B: 160, A: 255})
		}
	}

	contain, err := Resize(source, 800, 800, job.FitContain)
	if err != nil {
		t.Fatalf("contain: %v", err)
	}
	if got := contain.Bounds().Size(); got.X != 800 || got.Y != 450 {
		t.Fatalf("contain size = %v, want 800x450", got)
	}

	cover, err := Resize(source, 800, 800, job.FitCover)
	if err != nil {
		t.Fatalf("cover: %v", err)
	}
	if got := cover.Bounds().Size(); got.X != 800 || got.Y != 800 {
		t.Fatalf("cover size = %v, want 800x800", got)
	}
}
