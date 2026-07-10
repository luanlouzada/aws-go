package apihandler

import (
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-sdk-go-v2/aws/signer/v4"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/google/uuid"
	"github.com/luan-louzada/aws-go-image-resizer/internal/job"
)

type storedObject struct {
	key  string
	body []byte
}

type fakeS3 struct {
	objects []storedObject
}

func (fake *fakeS3) PutObject(_ context.Context, input *s3.PutObjectInput, _ ...func(*s3.Options)) (*s3.PutObjectOutput, error) {
	body, err := io.ReadAll(input.Body)
	if err != nil {
		return nil, err
	}
	fake.objects = append(fake.objects, storedObject{key: *input.Key, body: body})
	return &s3.PutObjectOutput{}, nil
}

func (fake *fakeS3) GetObject(context.Context, *s3.GetObjectInput, ...func(*s3.Options)) (*s3.GetObjectOutput, error) {
	panic("unexpected GetObject call")
}

type fakePresigner struct {
	postInput      *s3.PutObjectInput
	postConditions []any
}

func (fake *fakePresigner) PresignPostObject(_ context.Context, input *s3.PutObjectInput, optionFunctions ...func(*s3.PresignPostOptions)) (*s3.PresignedPostRequest, error) {
	options := s3.PresignPostOptions{}
	for _, optionFunction := range optionFunctions {
		optionFunction(&options)
	}
	fake.postInput = input
	fake.postConditions = options.Conditions
	return &s3.PresignedPostRequest{
		URL:    "https://example-bucket.s3.us-east-2.amazonaws.com",
		Values: map[string]string{"key": *input.Key, "policy": "signed-policy"},
	}, nil
}

func (fake *fakePresigner) PresignGetObject(context.Context, *s3.GetObjectInput, ...func(*s3.PresignOptions)) (*v4.PresignedHTTPRequest, error) {
	panic("unexpected PresignGetObject call")
}

func TestCreateUploadUsesAuthenticatedSubjectAndHardLimits(t *testing.T) {
	t.Parallel()

	owner := uuid.MustParse("018f47f2-6ad4-7d8a-a88e-7e00d8f94311")
	imageID := uuid.MustParse("018f47f2-8324-7ad7-a95b-fdf549f14a70")
	storage := &fakeS3{}
	presigner := &fakePresigner{}
	handler, err := New("images", storage, presigner)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	handler.newID = func() (uuid.UUID, error) { return imageID, nil }
	handler.now = func() time.Time { return time.Date(2026, 7, 10, 12, 0, 0, 0, time.UTC) }

	response, err := handler.Handle(context.Background(), events.APIGatewayV2HTTPRequest{
		RouteKey: "POST /uploads",
		Headers:  map[string]string{"content-type": "application/json; charset=utf-8"},
		Body:     `{"width":800,"height":600,"fit":"contain","content_type":"image/jpeg"}`,
		RequestContext: events.APIGatewayV2HTTPRequestContext{
			Authorizer: &events.APIGatewayV2HTTPRequestContextAuthorizerDescription{
				JWT: &events.APIGatewayV2HTTPRequestContextAuthorizerJWTDescription{
					Claims: map[string]string{"sub": owner.String()},
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("Handle() error = %v", err)
	}
	if response.StatusCode != 201 {
		t.Fatalf("status = %d, body = %s", response.StatusCode, response.Body)
	}

	wantOriginalKey := "originals/" + owner.String() + "/" + imageID.String()
	if got := *presigner.postInput.Key; got != wantOriginalKey {
		t.Fatalf("presigned key = %q, want %q", got, wantOriginalKey)
	}
	if !hasUploadSizeCondition(presigner.postConditions) {
		t.Fatal("presigned POST is missing content-length-range")
	}
	if len(storage.objects) != 1 {
		t.Fatalf("stored objects = %d, want 1", len(storage.objects))
	}

	var storedJob job.Job
	if err := json.Unmarshal(storage.objects[0].body, &storedJob); err != nil {
		t.Fatalf("decode stored job: %v", err)
	}
	if storedJob.Owner != owner.String() || storedJob.ID != imageID.String() {
		t.Fatalf("stored job owner/id = %s/%s", storedJob.Owner, storedJob.ID)
	}
	if !strings.HasPrefix(storage.objects[0].key, "jobs/"+owner.String()+"/") {
		t.Fatalf("job key is not isolated by subject: %s", storage.objects[0].key)
	}
}

func TestHandleRejectsMissingJWTContext(t *testing.T) {
	t.Parallel()

	handler, err := New("images", &fakeS3{}, &fakePresigner{})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	response, err := handler.Handle(context.Background(), events.APIGatewayV2HTTPRequest{RouteKey: "POST /uploads"})
	if err != nil {
		t.Fatalf("Handle() error = %v", err)
	}
	if response.StatusCode != 401 {
		t.Fatalf("status = %d, want 401", response.StatusCode)
	}
}

func hasUploadSizeCondition(conditions []any) bool {
	for _, condition := range conditions {
		values, ok := condition.([]any)
		if !ok || len(values) != 3 {
			continue
		}
		if values[0] == "content-length-range" && values[2] == job.MaxUploadBytes {
			return true
		}
	}
	return false
}
