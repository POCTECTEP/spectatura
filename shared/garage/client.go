// Package garage — доступ к object-хранилищу Garage (S3-совместимому)
// для датасетов (parquet) и весов моделей.
//
// Конфигурация клиента берётся из переменных окружения (см. .env.example):
//
//	GARAGE_HOST               — хост garage (в docker-сети: garage)
//	GARAGE_PORT               — порт S3 API (3900)
//	GARAGE_S3_REGION          — регион (по умолчанию garage)
//	GARAGE_DEFAULT_ACCESS_KEY — идентификатор ключа доступа,
//	                           который garage создаёт при первом запуске
//	GARAGE_DEFAULT_SECRET_KEY — секретный ключ того же ключа
//
// Бакеты проекта: datasets и models; создаются идемпотентно через EnsureBucket.
package garage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
)

// Имена бакетов проекта.
const (
	BucketDatasets = "datasets"
	BucketModels   = "models"
)

// Config — параметры подключения к garage.
type Config struct {
	Endpoint  string // адрес S3 API, например http://garage:3900
	Region    string // регион; пусто — garage
	AccessKey string // идентификатор ключа доступа
	SecretKey string // секретный ключ
}

// Client — S3-клиент для garage.
type Client struct {
	s3 *s3.Client
}

// NewClient создаёт клиент по явной конфигурации.
func NewClient(_ context.Context, cfg Config) (*Client, error) {
	if cfg.Endpoint == "" {
		return nil, errors.New("garage: endpoint пуст (задайте GARAGE_HOST и GARAGE_PORT)")
	}
	if cfg.AccessKey == "" {
		return nil, errors.New("garage: ключ доступа пуст (задайте GARAGE_DEFAULT_ACCESS_KEY)")
	}
	if cfg.SecretKey == "" {
		return nil, errors.New("garage: секретный ключ пуст (задайте GARAGE_DEFAULT_SECRET_KEY)")
	}
	region := cfg.Region
	if region == "" {
		region = "garage"
	}
	awsCfg, err := awsconfig.LoadDefaultConfig(context.Background(),
		awsconfig.WithRegion(region),
		awsconfig.WithCredentialsProvider(
			credentials.NewStaticCredentialsProvider(cfg.AccessKey, cfg.SecretKey, ""),
		),
	)
	if err != nil {
		return nil, fmt.Errorf("garage: aws config: %w", err)
	}
	client := s3.NewFromConfig(awsCfg, func(o *s3.Options) {
		o.BaseEndpoint = aws.String(cfg.Endpoint)
		o.UsePathStyle = true // garage не поддерживает vhost-style адресацию
	})
	return &Client{s3: client}, nil
}

// NewClientFromEnv создаёт клиент из переменных окружения (.env должен быть
// загружен заранее, например через shared/env.Load).
func NewClientFromEnv(_ context.Context) (*Client, error) {
	host := os.Getenv("GARAGE_HOST")
	port := os.Getenv("GARAGE_PORT")
	if host == "" || port == "" {
		return nil, errors.New("garage: GARAGE_HOST и GARAGE_PORT должны быть заданы")
	}
	cfg := Config{
		Endpoint: fmt.Sprintf("http://%s:%s", host, port),
		Region:   os.Getenv("GARAGE_S3_REGION"),
	}
	cfg.AccessKey = os.Getenv("GARAGE_DEFAULT_ACCESS_KEY")
	cfg.SecretKey = os.Getenv("GARAGE_DEFAULT_SECRET_KEY")
	return NewClient(context.Background(), cfg)
}

// EnsureBucket идемпотентно создаёт бакет, если его ещё нет.
func (c *Client) EnsureBucket(ctx context.Context, bucket string) error {
	if _, err := c.s3.HeadBucket(ctx, &s3.HeadBucketInput{Bucket: aws.String(bucket)}); err == nil {
		return nil // бакет уже есть
	}
	_, err := c.s3.CreateBucket(ctx, &s3.CreateBucketInput{Bucket: aws.String(bucket)})
	if err != nil {
		var owned *types.BucketAlreadyOwnedByYou
		var exists *types.BucketAlreadyExists
		if errors.As(err, &owned) || errors.As(err, &exists) {
			return nil // гонка: кто-то создал параллельно
		}
		return fmt.Errorf("garage: создать бакет %s: %w", bucket, err)
	}
	return nil
}

// Push загружает локальный файл в хранилище: bucket — бакет,
// key — путь объекта внутри бакета, localPath — файл на диске.
func (c *Client) Push(ctx context.Context, bucket, key, localPath string) error {
	f, err := os.Open(localPath)
	if err != nil {
		return fmt.Errorf("garage: открыть %s: %w", localPath, err)
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return fmt.Errorf("garage: stat %s: %w", localPath, err)
	}
	_, err = c.s3.PutObject(ctx, &s3.PutObjectInput{
		Bucket:        aws.String(bucket),
		Key:           aws.String(key),
		Body:          f,
		ContentLength: aws.Int64(st.Size()),
	})
	if err != nil {
		return fmt.Errorf("garage: put %s/%s: %w", bucket, key, err)
	}
	return nil
}

// Pull скачивает объект из хранилища в локальный файл;
// вложенные директории создаются автоматически.
func (c *Client) Pull(ctx context.Context, bucket, key, localPath string) error {
	out, err := c.s3.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return fmt.Errorf("garage: get %s/%s: %w", bucket, key, err)
	}
	defer out.Body.Close()
	dir := filepath.Dir(localPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("garage: создать директорию %s: %w", dir, err)
	}
	f, err := os.Create(localPath)
	if err != nil {
		return fmt.Errorf("garage: создать %s: %w", localPath, err)
	}
	if _, err := io.Copy(f, out.Body); err != nil {
		f.Close()
		return fmt.Errorf("garage: записать %s: %w", localPath, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("garage: закрыть %s: %w", localPath, err)
	}
	return nil
}

// Delete удаляет объект из бакета.
func (c *Client) Delete(ctx context.Context, bucket, key string) error {
	_, err := c.s3.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return fmt.Errorf("garage: delete %s/%s: %w", bucket, key, err)
	}
	return nil
}
