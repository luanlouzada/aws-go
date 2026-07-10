package main

import (
	"context"
	"log"
	"os"

	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/luan-louzada/aws-go-image-resizer/internal/apihandler"
)

func main() {
	bucket := os.Getenv("IMAGES_BUCKET")
	if bucket == "" {
		log.Fatal("IMAGES_BUCKET is required")
	}

	awsConfig, err := config.LoadDefaultConfig(context.Background())
	if err != nil {
		log.Fatalf("load AWS config: %v", err)
	}

	client := s3.NewFromConfig(awsConfig)
	handler, err := apihandler.New(bucket, client, s3.NewPresignClient(client))
	if err != nil {
		log.Fatalf("create handler: %v", err)
	}

	lambda.Start(handler.Handle)
}
