# go-musthave-shortener-tpl

Шаблон репозитория для трека «Сервис сокращения URL».

## Начало работы

1. Склонируйте репозиторий в любую подходящую директорию на вашем компьютере.
2. В корне репозитория выполните команду `go mod init <name>` (где `<name>` — адрес вашего репозитория на GitHub без префикса `https://`) для создания модуля.

## Обновление шаблона

Чтобы иметь возможность получать обновления автотестов и других частей шаблона, выполните команду:

```
git remote add -m v2 template https://github.com/Yandex-Practicum/go-musthave-shortener-tpl.git
```

Для обновления кода автотестов выполните команду:

```
git fetch template && git checkout template/v2 .github
```

Затем добавьте полученные изменения в свой репозиторий.

## Запуск автотестов

Для успешного запуска автотестов называйте ветки `iter<number>`, где `<number>` — порядковый номер инкремента. Например, в ветке с названием `iter4` запустятся автотесты для инкрементов с первого по четвёртый.

При мёрже ветки с инкрементом в основную ветку `main` будут запускаться все автотесты.

Подробнее про локальный и автоматический запуск читайте в [README автотестов](https://github.com/Yandex-Practicum/go-autotests).

## Структура проекта

Приведённая в этом репозитории структура проекта является рекомендуемой, но не обязательной.

Это лишь пример организации кода, который поможет вам в реализации сервиса.

При необходимости можно вносить изменения в структуру проекта, использовать любые библиотеки и предпочитаемые структурные паттерны организации кода приложения, например:
- **DDD** (Domain-Driven Design)
- **Clean Architecture**
- **Hexagonal Architecture**
- **Layered Architecture**

## Оптимизация памяти

Что сделано:

- `gzip.Writer` переиспользуется через `sync.Pool`;
- `GET /api/user/urls` пишет JSON потоково, без сборки всего ответа в памяти.

Результат `go tool pprof -top -diff_base=profiles/base.pprof profiles/result.pprof`:

```sh
File: shortener
Type: alloc_space
Time: 2026-12-25 00:04:23 +05
Showing nodes accounting for -1886.65MB, 69.23% of 2725.25MB total
Dropped 149 nodes (cum <= 13.63MB)
      flat  flat%   sum%        cum   cum%
 -846.78MB 31.07% 31.07%  -846.78MB 31.07%  slices.Grow[go.shape.[]uint8,go.shape.uint8] (inline)
 -554.28MB 20.34% 51.41% -1401.06MB 51.41%  encoding/json/v2.makeStructArshaler.func2
 -270.86MB  9.94% 61.35%  -270.86MB  9.94%  bytes.Clone (inline)
 -120.94MB  4.44% 65.79%  -120.94MB  4.44%  compress/flate.newFastEnc (inline)
   91.50MB  3.36% 62.43%    91.50MB  3.36%  reflect.unsafe_New
  -88.74MB  3.26% 65.69% -1853.37MB 68.01%  github.com/uzarra/url-shortener/internal/handler.(*Handler).GetUserURLs
      86MB  3.16% 62.53%   445.58MB 16.35%  github.com/uzarra/url-shortener/internal/handler.writeUserURLs
  -83.38MB  3.06% 65.59%   -83.38MB  3.06%  compress/flate.(*fastGen).addBlock
  -67.83MB  2.49% 68.08%  -206.54MB  7.58%  compress/flate.NewWriter (inline)
  -15.68MB  0.58% 68.65%   -15.68MB  0.58%  github.com/uzarra/url-shortener/internal/repository.(*Storage).GetURLsByUserID
  -12.77MB  0.47% 69.12%  -138.71MB  5.09%  compress/flate.(*compressor).init
   -3.40MB  0.12% 69.25%   -19.09MB   0.7%  github.com/uzarra/url-shortener/internal/service.(*Shortener).GetUserURLs
       1MB 0.037% 69.21%   -30.04MB  1.10%  github.com/uzarra/url-shortener/internal/handler.(*Handler).ShortenBatch
   -0.50MB 0.018% 69.23% -1885.14MB 69.17%  github.com/uzarra/url-shortener/internal/middleware.Gzip.func1
         0     0% 69.23%   260.56MB  9.56%  bufio.(*Writer).Flush
         0     0% 69.23%   260.56MB  9.56%  bufio.(*Writer).Write
         0     0% 69.23%   -76.14MB  2.79%  compress/flate.(*Writer).Write (inline)
         0     0% 69.23%   -84.88MB  3.11%  compress/flate.(*compressor).deflateFast
         0     0% 69.23%   -76.14MB  2.79%  compress/flate.(*compressor).write
         0     0% 69.23%   -83.38MB  3.06%  compress/flate.(*fastEncL6).encode
         0     0% 69.23%  -282.68MB 10.37%  compress/gzip.(*Writer).Write
         0     0% 69.23%   357.07MB 13.10%  encoding/json.(*Encoder).Encode
         0     0% 69.23% -1674.42MB 61.44%  encoding/json.Marshal (inline)
         0     0% 69.23%  -846.78MB 31.07%  encoding/json/internal/jsonwire.AppendQuote
         0     0% 69.23% -1674.42MB 61.44%  encoding/json/v2.Marshal
         0     0% 69.23%    93.50MB  3.43%  encoding/json/v2.MarshalEncode
         0     0% 69.23% -1401.06MB 51.41%  encoding/json/v2.makeSliceArshaler.func2
         0     0% 69.23%  -846.78MB 31.07%  encoding/json/v2.makeStringArshaler.func1
         0     0% 69.23% -1307.56MB 47.98%  encoding/json/v2.marshalEncode
         0     0% 69.23% -1885.15MB 69.17%  github.com/go-chi/chi/v5.(*Mux).ServeHTTP
         0     0% 69.23% -1883.41MB 69.11%  github.com/go-chi/chi/v5.(*Mux).routeHTTP
         0     0% 69.23%  -282.68MB 10.37%  github.com/uzarra/url-shortener/internal/middleware.(*compressWriter).Write
         0     0% 69.23% -1876.40MB 68.85%  github.com/uzarra/url-shortener/internal/middleware.Auth.func1.1
         0     0% 69.23% -1887.65MB 69.27%  github.com/uzarra/url-shortener/internal/middleware.Logger.func1.1
         0     0% 69.23% -1887.15MB 69.25%  net/http.(*conn).serve
         0     0% 69.23% -1887.65MB 69.27%  net/http.HandlerFunc.ServeHTTP
         0     0% 69.23% -1885.15MB 69.17%  net/http.serverHandler.ServeHTTP
         0     0% 69.23%    91.50MB  3.36%  reflect.New
```
