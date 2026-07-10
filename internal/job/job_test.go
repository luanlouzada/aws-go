package job

import (
	"errors"
	"testing"
)

func TestValidateRequest(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		request ResizeRequest
		wantErr bool
	}{
		{
			name: "valid contain",
			request: ResizeRequest{
				Width: 800, Height: 600, Fit: "contain", ContentType: "image/jpeg",
			},
		},
		{
			name: "default fit",
			request: ResizeRequest{
				Width: 320, Height: 320, ContentType: "image/png",
			},
		},
		{
			name: "dimension too small",
			request: ResizeRequest{
				Width: 10, Height: 600, Fit: "contain", ContentType: "image/jpeg",
			},
			wantErr: true,
		},
		{
			name: "unsupported media type",
			request: ResizeRequest{
				Width: 800, Height: 600, Fit: "cover", ContentType: "image/gif",
			},
			wantErr: true,
		},
	}

	for _, test := range tests {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			got, err := ValidateRequest(test.request)
			if test.wantErr {
				if !errors.Is(err, ErrInvalidRequest) {
					t.Fatalf("expected ErrInvalidRequest, got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("ValidateRequest() error = %v", err)
			}
			if got.Fit == "" {
				t.Fatal("fit was not normalized")
			}
		})
	}
}
