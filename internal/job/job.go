package job

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	StatusWaiting    = "waiting_upload"
	StatusProcessing = "processing"
	StatusCompleted  = "completed"
	StatusFailed     = "failed"

	FitContain = "contain"
	FitCover   = "cover"

	MinDimension    = 64
	MaxDimension    = 1920
	MaxOutputPixels = 4_000_000
	MaxInputPixels  = 25_000_000
	MaxUploadBytes  = 5 * 1024 * 1024
)

var ErrInvalidRequest = errors.New("parametros de redimensionamento invalidos")

type ResizeRequest struct {
	Width       int    `json:"width"`
	Height      int    `json:"height"`
	Fit         string `json:"fit"`
	ContentType string `json:"content_type"`
}

type Job struct {
	Version      int           `json:"version"`
	ID           string        `json:"id"`
	Owner        string        `json:"owner"`
	Status       string        `json:"status"`
	Request      ResizeRequest `json:"request"`
	OriginalKey  string        `json:"original_key"`
	OutputKey    string        `json:"output_key"`
	OutputWidth  int           `json:"output_width,omitempty"`
	OutputHeight int           `json:"output_height,omitempty"`
	Error        string        `json:"error,omitempty"`
	CreatedAt    time.Time     `json:"created_at"`
	UpdatedAt    time.Time     `json:"updated_at"`
}

func ValidateRequest(request ResizeRequest) (ResizeRequest, error) {
	request.Fit = strings.ToLower(strings.TrimSpace(request.Fit))
	request.ContentType = strings.ToLower(strings.TrimSpace(request.ContentType))

	if request.Fit == "" {
		request.Fit = FitContain
	}
	if request.Width < MinDimension || request.Width > MaxDimension {
		return ResizeRequest{}, fmt.Errorf("%w: width deve estar entre %d e %d", ErrInvalidRequest, MinDimension, MaxDimension)
	}
	if request.Height < MinDimension || request.Height > MaxDimension {
		return ResizeRequest{}, fmt.Errorf("%w: height deve estar entre %d e %d", ErrInvalidRequest, MinDimension, MaxDimension)
	}
	if request.Width*request.Height > MaxOutputPixels {
		return ResizeRequest{}, fmt.Errorf("%w: a imagem de saida excede %d pixels", ErrInvalidRequest, MaxOutputPixels)
	}
	if request.Fit != FitContain && request.Fit != FitCover {
		return ResizeRequest{}, fmt.Errorf("%w: fit deve ser contain ou cover", ErrInvalidRequest)
	}
	if request.ContentType != "image/jpeg" && request.ContentType != "image/png" {
		return ResizeRequest{}, fmt.Errorf("%w: apenas image/jpeg e image/png sao aceitos", ErrInvalidRequest)
	}

	return request, nil
}

func Extension(contentType string) string {
	if contentType == "image/png" {
		return "png"
	}
	return "jpg"
}
