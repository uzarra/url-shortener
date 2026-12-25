package handler_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"github.com/rs/zerolog"

	"github.com/uzarra/url-shortener/internal/api"
	"github.com/uzarra/url-shortener/internal/auth"
	"github.com/uzarra/url-shortener/internal/handler"
	"github.com/uzarra/url-shortener/internal/model"
	"github.com/uzarra/url-shortener/internal/repository"
	"github.com/uzarra/url-shortener/internal/service"
)

const baseURL = "http://localhost:8080"

type availableDB struct{}

func (availableDB) PingContext(context.Context) error { return nil }

func newExampleRouter(repo *repository.Storage) (http.Handler, *service.Deleter) {
	log := zerolog.Nop()
	deleter := service.NewDeleter(repo, log, 100, time.Second, 10)
	h := handler.New(service.NewShortener(repo, baseURL), deleter, availableDB{}, nil, log)
	return handler.NewRouter(h, log, auth.NewManager([]byte("example"), auth.TokenTTL)), deleter
}

func ExampleHandler_Shorten() {
	router, deleter := newExampleRouter(repository.NewStorage())
	defer deleter.Close()

	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("https://practicum.yandex.ru"))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	fmt.Println(rec.Code)
	fmt.Println(rec.Header().Get("Content-Type"))
	fmt.Println(strings.HasPrefix(rec.Body.String(), baseURL+"/"))

	// Output:
	// 201
	// text/plain
	// true
}

func ExampleHandler_Shorten_conflict() {
	repo := repository.NewStorage()
	_ = repo.Save(context.Background(), model.URL{ShortID: "abcd1234", OriginalURL: "https://practicum.yandex.ru"})
	router, deleter := newExampleRouter(repo)
	defer deleter.Close()

	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("https://practicum.yandex.ru"))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	fmt.Println(rec.Code)
	fmt.Println(rec.Body.String())

	// Output:
	// 409
	// http://localhost:8080/abcd1234
}

func ExampleHandler_Expand() {
	repo := repository.NewStorage()
	_ = repo.Save(context.Background(), model.URL{ShortID: "abcd1234", OriginalURL: "https://practicum.yandex.ru"})
	router, deleter := newExampleRouter(repo)
	defer deleter.Close()

	req := httptest.NewRequest(http.MethodGet, "/abcd1234", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	fmt.Println(rec.Code)
	fmt.Println(rec.Header().Get("Location"))

	// Output:
	// 307
	// https://practicum.yandex.ru
}

func ExampleHandler_ShortenInBody() {
	router, deleter := newExampleRouter(repository.NewStorage())
	defer deleter.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/shorten", strings.NewReader(`{"url":"https://practicum.yandex.ru"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	var resp api.ShortenResponse
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(rec.Code)
	fmt.Println(rec.Header().Get("Content-Type"))
	fmt.Println(strings.HasPrefix(resp.Result, baseURL+"/"))

	// Output:
	// 201
	// application/json
	// true
}

func ExampleHandler_ShortenBatch() {
	router, deleter := newExampleRouter(repository.NewStorage())
	defer deleter.Close()

	body := `[
		{"correlation_id":"first","original_url":"https://practicum.yandex.ru"},
		{"correlation_id":"second","original_url":"https://go.dev"}
	]`
	req := httptest.NewRequest(http.MethodPost, "/api/shorten/batch", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	var items []api.ShortenBatchResponseItem
	if err := json.NewDecoder(rec.Body).Decode(&items); err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(rec.Code)
	for _, item := range items {
		fmt.Println(item.CorrelationID, strings.HasPrefix(item.ShortURL, baseURL+"/"))
	}

	// Output:
	// 201
	// first true
	// second true
}

func ExampleHandler_GetUserURLs() {
	router, deleter := newExampleRouter(repository.NewStorage())
	defer deleter.Close()

	shortenReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("https://practicum.yandex.ru"))
	shortenRec := httptest.NewRecorder()
	router.ServeHTTP(shortenRec, shortenReq)

	req := httptest.NewRequest(http.MethodGet, "/api/user/urls", nil)
	for _, cookie := range shortenRec.Result().Cookies() {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	var items []api.UserURLResponseItem
	if err := json.NewDecoder(rec.Body).Decode(&items); err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(rec.Code)
	for _, item := range items {
		fmt.Println(item.OriginalURL, item.ShortURL == shortenRec.Body.String())
	}

	// Output:
	// 200
	// https://practicum.yandex.ru true
}

func ExampleHandler_DeleteUserURLs() {
	router, deleter := newExampleRouter(repository.NewStorage())

	shortenReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("https://practicum.yandex.ru"))
	shortenRec := httptest.NewRecorder()
	router.ServeHTTP(shortenRec, shortenReq)
	id := strings.TrimPrefix(shortenRec.Body.String(), baseURL+"/")

	req := httptest.NewRequest(http.MethodDelete, "/api/user/urls", strings.NewReader(`["`+id+`"]`))
	req.Header.Set("Content-Type", "application/json")
	for _, cookie := range shortenRec.Result().Cookies() {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	fmt.Println(rec.Code)

	deleter.Close()

	expandRec := httptest.NewRecorder()
	router.ServeHTTP(expandRec, httptest.NewRequest(http.MethodGet, "/"+id, nil))
	fmt.Println(expandRec.Code)

	// Output:
	// 202
	// 410
}

func ExampleHandler_Ping() {
	router, deleter := newExampleRouter(repository.NewStorage())
	defer deleter.Close()

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ping", nil))
	fmt.Println(rec.Code)

	// Output:
	// 200
}
