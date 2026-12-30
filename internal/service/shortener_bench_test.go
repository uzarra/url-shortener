package service

import (
	"context"
	"testing"

	"github.com/uzarra/url-shortener/internal/model"
	"github.com/uzarra/url-shortener/internal/repository"
)

func BenchmarkShortener_Expand(b *testing.B) {
	ctx := context.Background()
	repo := repository.NewStorage()
	if err := repo.Save(ctx, model.URL{ShortID: "abc12345", OriginalURL: "https://example.com/page"}); err != nil {
		b.Fatal(err)
	}
	svc := NewShortener(repo, "http://localhost:8080")
	b.ReportAllocs()
	for b.Loop() {
		if _, err := svc.Expand(ctx, "abc12345"); err != nil {
			b.Fatal(err)
		}
	}
}
