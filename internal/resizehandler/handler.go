package resizehandler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"log"
	"net/url"
	"strings"
	"time"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/google/uuid"
	"github.com/luan-louzada/aws-go-image-resizer/internal/imageproc"
	"github.com/luan-louzada/aws-go-image-resizer/internal/job"
)

type s3Client interface {
	PutObject(context.Context, *s3.PutObjectInput, ...func(*s3.Options)) (*s3.PutObjectOutput, error)
	GetObject(context.Context, *s3.GetObjectInput, ...func(*s3.Options)) (*s3.GetObjectOutput, error)
	HeadObject(context.Context, *s3.HeadObjectInput, ...func(*s3.Options)) (*s3.HeadObjectOutput, error)
	DeleteObject(context.Context, *s3.DeleteObjectInput, ...func(*s3.Options)) (*s3.DeleteObjectOutput, error)
}

type Handler struct {
	bucket string
	s3     s3Client
	now    func() time.Time
}

type invalidImageError struct {
	message string
}

func (err invalidImageError) Error() string { return err.message }

func New(bucket string, client s3Client) (*Handler, error) {
	if strings.TrimSpace(bucket) == "" || client == nil {
		return nil, errors.New("bucket e cliente S3 sao obrigatorios")
	}
	return &Handler{bucket: bucket, s3: client, now: time.Now}, nil
}

func (handler *Handler) Handle(ctx context.Context, event events.S3Event) error {
	for _, record := range event.Records {
		key, err := url.QueryUnescape(record.S3.Object.Key)
		if err != nil {
			log.Printf("invalid S3 object key: %v", err)
			continue
		}
		if !strings.HasPrefix(key, "originals/") {
			continue
		}

		if err := handler.process(ctx, key); err != nil {
			var invalid invalidImageError
			if errors.As(err, &invalid) {
				if failErr := handler.failJob(ctx, key, invalid.message); failErr != nil {
					return failErr
				}
				if _, deleteErr := handler.s3.DeleteObject(ctx, &s3.DeleteObjectInput{
					Bucket: aws.String(handler.bucket),
					Key:    aws.String(key),
				}); deleteErr != nil {
					log.Printf("delete rejected original %s: %v", key, deleteErr)
				}
				continue
			}
			return fmt.Errorf("process %s: %w", key, err)
		}
	}
	return nil
}

func (handler *Handler) process(ctx context.Context, originalKey string) error {
	owner, id, err := parseOriginalKey(originalKey)
	if err != nil {
		return invalidImageError{message: "chave do objeto invalida"}
	}
	jobKey := fmt.Sprintf("jobs/%s/%s.json", owner, id)

	metadata, err := handler.readJob(ctx, jobKey)
	if err != nil {
		return fmt.Errorf("read job: %w", err)
	}
	if metadata.Owner != owner || metadata.ID != id || metadata.OriginalKey != originalKey {
		return invalidImageError{message: "upload nao corresponde ao job"}
	}
	if metadata.Status == job.StatusCompleted || metadata.Status == job.StatusFailed {
		return nil
	}

	metadata.Status = job.StatusProcessing
	metadata.Error = ""
	metadata.UpdatedAt = handler.now().UTC()
	if err := handler.writeJob(ctx, jobKey, metadata); err != nil {
		return fmt.Errorf("mark processing: %w", err)
	}

	head, err := handler.s3.HeadObject(ctx, &s3.HeadObjectInput{
		Bucket: aws.String(handler.bucket),
		Key:    aws.String(originalKey),
	})
	if err != nil {
		return fmt.Errorf("head original: %w", err)
	}
	contentLength := aws.ToInt64(head.ContentLength)
	if contentLength <= 0 || contentLength > job.MaxUploadBytes {
		return invalidImageError{message: "a imagem deve ter no maximo 5 MB"}
	}
	if contentType := strings.ToLower(strings.TrimSpace(aws.ToString(head.ContentType))); contentType != metadata.Request.ContentType {
		return invalidImageError{message: "o Content-Type enviado nao corresponde ao solicitado"}
	}

	object, err := handler.s3.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(handler.bucket),
		Key:    aws.String(originalKey),
	})
	if err != nil {
		return fmt.Errorf("get original: %w", err)
	}
	data, readErr := io.ReadAll(io.LimitReader(object.Body, job.MaxUploadBytes+1))
	closeErr := object.Body.Close()
	if readErr != nil {
		return fmt.Errorf("read original: %w", readErr)
	}
	if closeErr != nil {
		log.Printf("close original body: %v", closeErr)
	}
	if len(data) == 0 || len(data) > job.MaxUploadBytes {
		return invalidImageError{message: "a imagem deve ter no maximo 5 MB"}
	}

	configuration, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return invalidImageError{message: "arquivo JPEG ou PNG invalido"}
	}
	expectedFormat := "jpeg"
	if metadata.Request.ContentType == "image/png" {
		expectedFormat = "png"
	}
	if format != expectedFormat {
		return invalidImageError{message: "o conteudo do arquivo nao corresponde ao Content-Type"}
	}
	if configuration.Width <= 0 || configuration.Height <= 0 ||
		int64(configuration.Width)*int64(configuration.Height) > job.MaxInputPixels {
		return invalidImageError{message: "a imagem original excede 25 megapixels"}
	}

	source, decodedFormat, err := image.Decode(bytes.NewReader(data))
	if err != nil || decodedFormat != expectedFormat {
		return invalidImageError{message: "nao foi possivel decodificar a imagem"}
	}
	resized, err := imageproc.Resize(source, metadata.Request.Width, metadata.Request.Height, metadata.Request.Fit)
	if err != nil {
		return invalidImageError{message: "nao foi possivel redimensionar a imagem"}
	}

	var output bytes.Buffer
	if expectedFormat == "png" {
		encoder := png.Encoder{CompressionLevel: png.BestSpeed}
		err = encoder.Encode(&output, resized)
	} else {
		err = jpeg.Encode(&output, resized, &jpeg.Options{Quality: 85})
	}
	if err != nil {
		return fmt.Errorf("encode output: %w", err)
	}

	_, err = handler.s3.PutObject(ctx, &s3.PutObjectInput{
		Bucket:       aws.String(handler.bucket),
		Key:          aws.String(metadata.OutputKey),
		Body:         bytes.NewReader(output.Bytes()),
		ContentType:  aws.String(metadata.Request.ContentType),
		CacheControl: aws.String("private, max-age=300"),
		Metadata: map[string]string{
			"image-id": id,
			"owner":    owner,
		},
	})
	if err != nil {
		return fmt.Errorf("put resized: %w", err)
	}

	metadata.Status = job.StatusCompleted
	metadata.OutputWidth = resized.Bounds().Dx()
	metadata.OutputHeight = resized.Bounds().Dy()
	metadata.Error = ""
	metadata.UpdatedAt = handler.now().UTC()
	if err := handler.writeJob(ctx, jobKey, metadata); err != nil {
		return fmt.Errorf("mark completed: %w", err)
	}
	return nil
}

func (handler *Handler) failJob(ctx context.Context, originalKey, message string) error {
	owner, id, err := parseOriginalKey(originalKey)
	if err != nil {
		return nil
	}
	jobKey := fmt.Sprintf("jobs/%s/%s.json", owner, id)
	metadata, err := handler.readJob(ctx, jobKey)
	if err != nil {
		return fmt.Errorf("read failed job: %w", err)
	}
	metadata.Status = job.StatusFailed
	metadata.Error = message
	metadata.UpdatedAt = handler.now().UTC()
	if err := handler.writeJob(ctx, jobKey, metadata); err != nil {
		return fmt.Errorf("mark failed: %w", err)
	}
	return nil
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

func parseOriginalKey(key string) (owner string, id string, err error) {
	parts := strings.Split(key, "/")
	if len(parts) != 3 || parts[0] != "originals" {
		return "", "", errors.New("invalid original key")
	}
	ownerID, err := uuid.Parse(parts[1])
	if err != nil {
		return "", "", errors.New("invalid owner")
	}
	imageID, err := uuid.Parse(parts[2])
	if err != nil {
		return "", "", errors.New("invalid image id")
	}
	return ownerID.String(), imageID.String(), nil
}
