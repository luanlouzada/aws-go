package apihandler

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-sdk-go-v2/aws"
	v4 "github.com/aws/aws-sdk-go-v2/aws/signer/v4"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/smithy-go"
	"github.com/google/uuid"
	"github.com/luan-louzada/aws-go-image-resizer/internal/job"
)

const (
	maxRequestBodyBytes = 4 * 1024
	presignTTL          = 2 * time.Minute
)

type s3Client interface {
	PutObject(context.Context, *s3.PutObjectInput, ...func(*s3.Options)) (*s3.PutObjectOutput, error)
	GetObject(context.Context, *s3.GetObjectInput, ...func(*s3.Options)) (*s3.GetObjectOutput, error)
}

type presignClient interface {
	PresignPostObject(context.Context, *s3.PutObjectInput, ...func(*s3.PresignPostOptions)) (*s3.PresignedPostRequest, error)
	PresignGetObject(context.Context, *s3.GetObjectInput, ...func(*s3.PresignOptions)) (*v4.PresignedHTTPRequest, error)
}

type Handler struct {
	bucket    string
	s3        s3Client
	presigner presignClient
	now       func() time.Time
	newID     func() (uuid.UUID, error)
}

type uploadResponse struct {
	ImageID   string     `json:"image_id"`
	Status    string     `json:"status"`
	Upload    uploadForm `json:"upload"`
	ExpiresIn int64      `json:"expires_in"`
}

type uploadForm struct {
	Method string            `json:"method"`
	URL    string            `json:"url"`
	Fields map[string]string `json:"fields"`
}

type statusResponse struct {
	ImageID     string `json:"image_id"`
	Status      string `json:"status"`
	Width       int    `json:"width,omitempty"`
	Height      int    `json:"height,omitempty"`
	DownloadURL string `json:"download_url,omitempty"`
	ExpiresIn   int64  `json:"expires_in,omitempty"`
	Error       string `json:"error,omitempty"`
}

func New(bucket string, client s3Client, presigner presignClient) (*Handler, error) {
	if strings.TrimSpace(bucket) == "" || client == nil || presigner == nil {
		return nil, errors.New("bucket e clientes S3 sao obrigatorios")
	}
	return &Handler{
		bucket:    bucket,
		s3:        client,
		presigner: presigner,
		now:       time.Now,
		newID:     uuid.NewV7,
	}, nil
}

func (handler *Handler) Handle(ctx context.Context, request events.APIGatewayV2HTTPRequest) (events.APIGatewayV2HTTPResponse, error) {
	owner, err := authenticatedOwner(request)
	if err != nil {
		return jsonResponse(http.StatusUnauthorized, map[string]string{"error": "token JWT ausente ou invalido"}), nil
	}

	switch request.RouteKey {
	case "POST /uploads":
		return handler.createUpload(ctx, request, owner), nil
	case "GET /images/{id}":
		return handler.getStatus(ctx, request.PathParameters["id"], owner), nil
	default:
		return jsonResponse(http.StatusNotFound, map[string]string{"error": "rota nao encontrada"}), nil
	}
}

func (handler *Handler) createUpload(ctx context.Context, event events.APIGatewayV2HTTPRequest, owner string) events.APIGatewayV2HTTPResponse {
	if !isJSONContentType(event.Headers) {
		return jsonResponse(http.StatusUnsupportedMediaType, map[string]string{"error": "Content-Type deve ser application/json"})
	}

	body, err := eventBody(event)
	if err != nil {
		return jsonResponse(http.StatusBadRequest, map[string]string{"error": err.Error()})
	}

	var input job.ResizeRequest
	decoder := json.NewDecoder(io.LimitReader(bytes.NewReader(body), maxRequestBodyBytes+1))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		return jsonResponse(http.StatusBadRequest, map[string]string{"error": "JSON invalido"})
	}
	if err := ensureJSONEOF(decoder); err != nil {
		return jsonResponse(http.StatusBadRequest, map[string]string{"error": "o corpo deve conter um unico objeto JSON"})
	}

	input, err = job.ValidateRequest(input)
	if err != nil {
		return jsonResponse(http.StatusBadRequest, map[string]string{"error": err.Error()})
	}

	imageID, err := handler.newID()
	if err != nil {
		log.Printf("generate image id: %v", err)
		return internalError()
	}

	id := imageID.String()
	originalKey := fmt.Sprintf("originals/%s/%s", owner, id)
	outputKey := fmt.Sprintf("resized/%s/%s.%s", owner, id, job.Extension(input.ContentType))
	jobKey := fmt.Sprintf("jobs/%s/%s.json", owner, id)

	post, err := handler.presigner.PresignPostObject(ctx, &s3.PutObjectInput{
		Bucket:      aws.String(handler.bucket),
		Key:         aws.String(originalKey),
		ContentType: aws.String(input.ContentType),
	}, func(options *s3.PresignPostOptions) {
		options.Expires = presignTTL
		options.Conditions = []any{
			[]any{"content-length-range", 1, job.MaxUploadBytes},
			map[string]string{"Content-Type": input.ContentType},
			map[string]string{"success_action_status": "201"},
		}
	})
	if err != nil {
		log.Printf("presign upload: %v", err)
		return internalError()
	}
	post.Values["Content-Type"] = input.ContentType
	post.Values["success_action_status"] = "201"

	now := handler.now().UTC()
	metadata := job.Job{
		Version:     1,
		ID:          id,
		Owner:       owner,
		Status:      job.StatusWaiting,
		Request:     input,
		OriginalKey: originalKey,
		OutputKey:   outputKey,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := handler.writeJob(ctx, jobKey, metadata); err != nil {
		log.Printf("write job: %v", err)
		return internalError()
	}

	return jsonResponse(http.StatusCreated, uploadResponse{
		ImageID: id,
		Status:  job.StatusWaiting,
		Upload: uploadForm{
			Method: http.MethodPost,
			URL:    post.URL,
			Fields: post.Values,
		},
		ExpiresIn: int64(presignTTL / time.Second),
	})
}

func (handler *Handler) getStatus(ctx context.Context, rawID, owner string) events.APIGatewayV2HTTPResponse {
	imageID, err := uuid.Parse(rawID)
	if err != nil {
		return jsonResponse(http.StatusBadRequest, map[string]string{"error": "image_id invalido"})
	}
	id := imageID.String()
	jobKey := fmt.Sprintf("jobs/%s/%s.json", owner, id)

	metadata, err := handler.readJob(ctx, jobKey)
	if isNotFound(err) {
		return jsonResponse(http.StatusNotFound, map[string]string{"error": "imagem nao encontrada"})
	}
	if err != nil {
		log.Printf("read job: %v", err)
		return internalError()
	}
	if metadata.Owner != owner || metadata.ID != id {
		return jsonResponse(http.StatusNotFound, map[string]string{"error": "imagem nao encontrada"})
	}

	response := statusResponse{
		ImageID: id,
		Status:  metadata.Status,
		Width:   metadata.OutputWidth,
		Height:  metadata.OutputHeight,
		Error:   metadata.Error,
	}
	if metadata.Status == job.StatusCompleted {
		download, err := handler.presigner.PresignGetObject(ctx, &s3.GetObjectInput{
			Bucket: aws.String(handler.bucket),
			Key:    aws.String(metadata.OutputKey),
		}, func(options *s3.PresignOptions) {
			options.Expires = presignTTL
		})
		if err != nil {
			log.Printf("presign download: %v", err)
			return internalError()
		}
		response.DownloadURL = download.URL
		response.ExpiresIn = int64(presignTTL / time.Second)
	}

	return jsonResponse(http.StatusOK, response)
}

func (handler *Handler) writeJob(ctx context.Context, key string, metadata job.Job) error {
	payload, err := json.Marshal(metadata)
	if err != nil {
		return fmt.Errorf("marshal job: %w", err)
	}
	_, err = handler.s3.PutObject(ctx, &s3.PutObjectInput{
		Bucket:       aws.String(handler.bucket),
		Key:          aws.String(key),
		Body:         bytes.NewReader(payload),
		ContentType:  aws.String("application/json"),
		CacheControl: aws.String("no-store"),
	})
	return err
}

func (handler *Handler) readJob(ctx context.Context, key string) (job.Job, error) {
	object, err := handler.s3.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(handler.bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return job.Job{}, err
	}
	defer object.Body.Close()

	var metadata job.Job
	decoder := json.NewDecoder(io.LimitReader(object.Body, 64*1024))
	if err := decoder.Decode(&metadata); err != nil {
		return job.Job{}, fmt.Errorf("decode job: %w", err)
	}
	return metadata, nil
}

func authenticatedOwner(request events.APIGatewayV2HTTPRequest) (string, error) {
	if request.RequestContext.Authorizer == nil || request.RequestContext.Authorizer.JWT == nil {
		return "", errors.New("missing JWT authorizer")
	}
	subject := request.RequestContext.Authorizer.JWT.Claims["sub"]
	id, err := uuid.Parse(subject)
	if err != nil {
		return "", errors.New("invalid subject")
	}
	return id.String(), nil
}

func eventBody(event events.APIGatewayV2HTTPRequest) ([]byte, error) {
	var body []byte
	if event.IsBase64Encoded {
		decoded, err := base64.StdEncoding.DecodeString(event.Body)
		if err != nil {
			return nil, errors.New("corpo base64 invalido")
		}
		body = decoded
	} else {
		body = []byte(event.Body)
	}
	if len(body) == 0 || len(body) > maxRequestBodyBytes {
		return nil, fmt.Errorf("o corpo deve ter entre 1 e %d bytes", maxRequestBodyBytes)
	}
	return body, nil
}

func ensureJSONEOF(decoder *json.Decoder) error {
	var extra any
	err := decoder.Decode(&extra)
	if errors.Is(err, io.EOF) {
		return nil
	}
	return errors.New("extra JSON value")
}

func isJSONContentType(headers map[string]string) bool {
	for name, value := range headers {
		if strings.EqualFold(name, "Content-Type") {
			mediaType := strings.TrimSpace(strings.SplitN(value, ";", 2)[0])
			return strings.EqualFold(mediaType, "application/json")
		}
	}
	return false
}

func isNotFound(err error) bool {
	if err == nil {
		return false
	}
	var apiError smithy.APIError
	return errors.As(err, &apiError) && (apiError.ErrorCode() == "NoSuchKey" || apiError.ErrorCode() == "NotFound")
}

func jsonResponse(status int, body any) events.APIGatewayV2HTTPResponse {
	payload, err := json.Marshal(body)
	if err != nil {
		status = http.StatusInternalServerError
		payload = []byte(`{"error":"erro interno do servidor"}`)
	}
	return events.APIGatewayV2HTTPResponse{
		StatusCode: status,
		Headers: map[string]string{
			"Content-Type":  "application/json; charset=utf-8",
			"Cache-Control": "no-store",
			"Pragma":        "no-cache",
		},
		Body: string(payload),
	}
}

func internalError() events.APIGatewayV2HTTPResponse {
	return jsonResponse(http.StatusInternalServerError, map[string]string{"error": "erro interno do servidor"})
}
