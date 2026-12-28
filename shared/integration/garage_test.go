package integration

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	shgarage "project/shared/garage"
)

// TestGaragePullPush — round-trip файла через бакет garage: Push → Pull → сравнение байт,
// плюс проверка, что Pull несуществующего объекта возвращает ошибку.
//
// Требует живой garage (TEST_GARAGE_ENDPOINT + ключи); если переменные не заданы — SKIP.
// Тестовый объект создаётся с префиксом integration-test/ и удаляется после теста
// (в сам бакет datasets ничего постороннего не остаётся).
func TestGaragePullPush(t *testing.T) {
	endpoint := os.Getenv("TEST_GARAGE_ENDPOINT")
	accessKey := os.Getenv("TEST_GARAGE_ACCESS_KEY")
	secretKey := os.Getenv("TEST_GARAGE_SECRET_KEY")
	if endpoint == "" || accessKey == "" || secretKey == "" {
		t.Skip("TEST_GARAGE_ENDPOINT/ACCESS_KEY/SECRET_KEY не заданы — garage не поднят")
	}

	region := os.Getenv("TEST_GARAGE_REGION")
	bucket := os.Getenv("TEST_GARAGE_BUCKET")
	if bucket == "" {
		bucket = "datasets"
	}

	ctx := context.Background()
	cl, err := shgarage.NewClient(ctx, shgarage.Config{
		Endpoint:  endpoint,
		Region:    region,
		AccessKey: accessKey,
		SecretKey: secretKey,
	})
	if err != nil {
		t.Fatalf("garage client: %v", err)
	}

	if err := cl.EnsureBucket(ctx, bucket); err != nil {
		t.Fatalf("ensure bucket %s: %v", bucket, err)
	}

	key := fmt.Sprintf("integration-test/pullpush-%d", time.Now().Unix())
	src := filepath.Join(t.TempDir(), "roundtrip.parquet")
	want := []byte("garage integration test: parquet-like payload\n")
	if err := os.WriteFile(src, want, 0o644); err != nil {
		t.Fatalf("write source file: %v", err)
	}
	t.Cleanup(func() {
		if err := cl.Delete(context.Background(), bucket, key); err != nil {
			t.Logf("cleanup: unable to delete %s/%s: %v", bucket, key, err)
		}
	})

	if err := cl.Push(ctx, bucket, key, src); err != nil {
		t.Fatalf("push: %v", err)
	}

	// Pull в несуществующую вложенную директорию — директория должна создаться
	dst := filepath.Join(t.TempDir(), "nested", "roundtrip.parquet")
	if err := cl.Pull(ctx, bucket, key, dst); err != nil {
		t.Fatalf("pull: %v", err)
	}
	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatalf("read pulled file: %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("round-trip mismatch: %q != %q", got, want)
	}

	// Pull несуществующего объекта должен вернуть ошибку, а не пустой файл
	if err := cl.Pull(ctx, bucket, "integration-test/no-such-object", filepath.Join(t.TempDir(), "x")); err == nil {
		t.Fatal("pull несуществующего объекта не вернул ошибку")
	}
}
