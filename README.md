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
- `GET /api/user/urls` пишет JSON потоково, без сборки всего ответа в памяти;
- все элементы ответа кодируются через указатель на одну переменную, без аллокаций на каждый элемент.

Итог: за один и тот же сценарий нагрузки сервис выделяет 698 МБ вместо 3144 МБ, то есть на 78% меньше.
Повторный замер дал 675 МБ вместо 3129 МБ.

### Сценарий нагрузки

`cmd/loadgen` от имени одного пользователя последовательно отправляет:

| Запрос | Количество |
|---|---|
| `POST /api/shorten/batch` по 100 URL | 50 |
| `POST /` | 1000 |
| `GET /{id}` | 5000 |
| `GET /api/user/urls`, по 6000 URL в ответе, со сжатием gzip | 500 |

Сервер хранит данные в памяти, аудит выключен. Профиль `allocs` снимается сразу после нагрузки и
показывает всю память, выделенную с запуска сервера (`alloc_space`).

### Как воспроизвести

Сборка текущей версии и версии до оптимизаций. Вторая — это коммит `535d920`, где уже есть pprof, с
обработчиком и gzip из предыдущего коммита `e043c9f`:

```sh
DIR=$(mktemp -d)
go build -trimpath -o "$DIR/loadgen" ./cmd/loadgen
go build -trimpath -o "$DIR/shortener_result" ./cmd/shortener

mkdir "$DIR/base"
git archive 535d920 | tar -x -C "$DIR/base"
for f in internal/handler/shortener.go internal/middleware/gzip.go; do
  git show "e043c9f:$f" > "$DIR/base/$f"
done
(cd "$DIR/base" && go build -trimpath -o "$DIR/shortener_base" ./cmd/shortener)
```

Замер. Сервер запускается заново для каждой версии:

```sh
SERVER_ADDRESS=localhost:8080 PPROF_ADDR=localhost:6060 "$DIR/shortener_base"
```

В другом терминале с тем же значением `DIR`:

```sh
"$DIR/loadgen" -addr http://localhost:8080
curl -sf http://localhost:6060/debug/pprof/allocs -o profiles/base.pprof
```

Затем то же самое для `shortener_result` и `profiles/result.pprof`.

### Разбор профиля

До оптимизаций 97% памяти выделял `GET /api/user/urls`:

- `json.Marshal` — 2125 МБ (68%): ответ целиком собирался в растущем буфере (`slices.Grow`) и затем
  копировался (`bytes.Clone`);
- `flate.NewWriter` — 399 МБ (13%): новый `gzip.Writer` создавался на каждый ответ;
- срез `[]api.UserURLResponseItem` в обработчике — 89 МБ (3%).

Что изменилось:

- `json.Marshal`, `slices.Grow` и `bytes.Clone` ушли из заметных строк профиля;
- `flate.NewWriter` — 199 МБ, вдвое меньше;
- у `writeUserURLs` собственных аллокаций в профиле нет.

Положительные значения в diff не означают, что код стал выделять больше:

- `writeUserURLs` и `json.(*Encoder).Encode` положительны только в столбце `cum`. Раньше `gzip.Writer`
  вызывался из `GetUserURLs` напрямую, а теперь через них, поэтому его память учитывается и в этих строках;
- код `service.(*Shortener).GetUserURLs` не менялся. Небольшой прирост — погрешность: профиль
  строится по выборке аллокаций. С `GODEBUG=memprofilerate=1`, то есть без выборки, обе версии
  выделяют там почти поровну, 349 и 345 МБ, а общий итог — 614 МБ вместо 2841 МБ, тоже на 78% меньше.

### Сравнение профилей

Результат `go tool pprof -top -unit=mb -diff_base=profiles/base.pprof profiles/result.pprof`:

```
File: shortener_result
Type: alloc_space
Time: 2026-12-29 20:54:55 +05
Showing nodes accounting for -2458.62MB, 78.21% of 3143.58MB total
Dropped 180 nodes (cum <= 15.72MB)
      flat  flat%   sum%        cum   cum%
-1477.91MB 47.01% 47.01% -1477.91MB 47.01%  slices.Grow[go.shape.[]uint8,go.shape.uint8] (inline)
 -368.24MB 11.71% 58.73%  -368.24MB 11.71%  bytes.Clone (inline)
 -275.48MB  8.76% 67.49% -1752.90MB 55.76%  encoding/json/v2.makeStructArshaler.func2
 -108.05MB  3.44% 70.93%  -108.05MB  3.44%  compress/flate.newFastEnc (inline)
  -89.24MB  2.84% 73.77% -2415.10MB 76.83%  github.com/uzarra/url-shortener/internal/handler.(*Handler).GetUserURLs
  -76.15MB  2.42% 76.19%  -200.26MB  6.37%  compress/flate.NewWriter (inline)
  -71.78MB  2.28% 78.47%   -71.78MB  2.28%  compress/flate.(*fastGen).addBlock
   25.79MB  0.82% 77.65%    37.39MB  1.19%  github.com/uzarra/url-shortener/internal/service.(*Shortener).GetUserURLs
  -17.55MB  0.56% 78.21%  -124.11MB  3.95%  compress/flate.(*compressor).init
         0     0% 78.21%   -63.04MB  2.01%  compress/flate.(*Writer).Write (inline)
         0     0% 78.21%   -72.28MB  2.30%  compress/flate.(*compressor).deflateFast
         0     0% 78.21%   -63.04MB  2.01%  compress/flate.(*compressor).write
         0     0% 78.21%   -71.78MB  2.28%  compress/flate.(*fastEncL6).encode
         0     0% 78.21%  -263.29MB  8.38%  compress/gzip.(*Writer).Write
         0     0% 78.21%    86.74MB  2.76%  encoding/json.(*Encoder).Encode
         0     0% 78.21% -2124.14MB 67.57%  encoding/json.Marshal (inline)
         0     0% 78.21% -1477.91MB 47.01%  encoding/json/internal/jsonwire.AppendQuote
         0     0% 78.21% -2124.14MB 67.57%  encoding/json/v2.Marshal
         0     0% 78.21% -1752.90MB 55.76%  encoding/json/v2.makeSliceArshaler.func2
         0     0% 78.21% -1477.41MB 47.00%  encoding/json/v2.makeStringArshaler.func1
         0     0% 78.21% -1752.90MB 55.76%  encoding/json/v2.marshalEncode
         0     0% 78.21% -2449.46MB 77.92%  github.com/go-chi/chi/v5.(*Mux).ServeHTTP
         0     0% 78.21% -2440.22MB 77.63%  github.com/go-chi/chi/v5.(*Mux).routeHTTP
         0     0% 78.21%   -26.17MB  0.83%  github.com/uzarra/url-shortener/internal/handler.(*Handler).ShortenBatch
         0     0% 78.21%   273.43MB  8.70%  github.com/uzarra/url-shortener/internal/handler.writeUserURLs
         0     0% 78.21%  -263.29MB  8.38%  github.com/uzarra/url-shortener/internal/middleware.(*compressWriter).Write
         0     0% 78.21% -2436.72MB 77.51%  github.com/uzarra/url-shortener/internal/middleware.Auth.func1.1
         0     0% 78.21% -2446.96MB 77.84%  github.com/uzarra/url-shortener/internal/middleware.Gzip.func1
         0     0% 78.21% -2445.96MB 77.81%  github.com/uzarra/url-shortener/internal/middleware.Logger.func1.1
         0     0% 78.21% -2445.46MB 77.79%  net/http.(*conn).serve
         0     0% 78.21% -2446.46MB 77.82%  net/http.HandlerFunc.ServeHTTP
         0     0% 78.21% -2449.96MB 77.94%  net/http.serverHandler.ServeHTTP
```
