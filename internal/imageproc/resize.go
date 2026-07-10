package imageproc

import (
	"fmt"
	"image"
	"math"

	"github.com/luan-louzada/aws-go-image-resizer/internal/job"
	"golang.org/x/image/draw"
)

func Resize(source image.Image, width, height int, fit string) (*image.NRGBA, error) {
	if source == nil || width <= 0 || height <= 0 {
		return nil, fmt.Errorf("imagem ou dimensoes invalidas")
	}

	bounds := source.Bounds()
	if bounds.Dx() <= 0 || bounds.Dy() <= 0 {
		return nil, fmt.Errorf("imagem sem dimensoes")
	}

	sourceRect := bounds
	outputWidth := width
	outputHeight := height

	switch fit {
	case job.FitContain:
		scale := math.Min(float64(width)/float64(bounds.Dx()), float64(height)/float64(bounds.Dy()))
		outputWidth = max(1, int(math.Round(float64(bounds.Dx())*scale)))
		outputHeight = max(1, int(math.Round(float64(bounds.Dy())*scale)))
	case job.FitCover:
		targetRatio := float64(width) / float64(height)
		sourceRatio := float64(bounds.Dx()) / float64(bounds.Dy())
		if sourceRatio > targetRatio {
			cropWidth := max(1, int(math.Round(float64(bounds.Dy())*targetRatio)))
			offset := (bounds.Dx() - cropWidth) / 2
			sourceRect.Min.X = bounds.Min.X + offset
			sourceRect.Max.X = sourceRect.Min.X + cropWidth
		} else {
			cropHeight := max(1, int(math.Round(float64(bounds.Dx())/targetRatio)))
			offset := (bounds.Dy() - cropHeight) / 2
			sourceRect.Min.Y = bounds.Min.Y + offset
			sourceRect.Max.Y = sourceRect.Min.Y + cropHeight
		}
	default:
		return nil, fmt.Errorf("fit desconhecido: %s", fit)
	}

	destination := image.NewNRGBA(image.Rect(0, 0, outputWidth, outputHeight))
	draw.CatmullRom.Scale(destination, destination.Bounds(), source, sourceRect, draw.Src, nil)
	return destination, nil
}
