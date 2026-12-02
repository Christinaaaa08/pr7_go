# Практична робота №7 — gRPC-сервер обробки медіа на Go

## Мета
Зробити gRPC-сервер, який приймає завдання на обробку медіафайлу, зберігає його та показує статус цього завдання.

## Що це за програма
Це сервер на порту **50051**. Він уміє дві речі:

- **SubmitJob** — прийняти нове завдання й повернути його `job_id`;
- **GetJobStatus** — показати стан завдання за `job_id`.

Завдання зберігаються в пам’яті. Після перезапуску сервера вони зникають.

## Що потрібно встановити

1. **Go** — з офіційного сайту <https://go.dev/dl/> (Windows installer `.msi`).
2. Для перевірки бажано **grpcurl** — маленька консольна програма для gRPC-запитів.

Перевірити Go:

```powershell
go version
```

Має бути щось на кшталт:

```text
go version go1.27.4 windows/amd64
```

Якщо `go` не знайдено — перезапустити термінал або додати `C:\Program Files\Go\bin` у `PATH`.

`grpcurl` можна встановити через Winget:

```powershell
winget install grpcurl
```
 Якщо `grpcurl` не хочеться ставити, нічого страшного: сервер усе одно запуститься. Просто перевіряти запити треба буде своїм клієнтом.


Файли `media.pb.go` і `media_grpc.pb.go` створюються автоматично з `media.proto`. Руками їх не редагують.

## Як запустити

```powershell
cd "C:\Users\chris\pr7_go"
go run ./cmd/server
```

У консолі буде:

```text
[СЕРВЕР] Media Processing gRPC-сервер слухає :50051
```

Сервер працює, поки його не зупинити через `Ctrl + C`.

## Скріншот 1 — запуск сервера

![Запуск сервера](screenshots/server.png)

## Як перевірити через grpcurl

У **другому** терміналі.

### Перевірити, що сервер відповідає

```powershell
grpcurl -plaintext localhost:50051 list
```

Має з’явитися сервіс `media.MediaService`.

### Створити завдання

```powershell
grpcurl -plaintext -d '{\"client_id\":\"agent-01\",\"filename\":\"video.mp4\",\"target_format\":\"MEDIA_FORMAT_MP4\",\"quality_level\":80}' localhost:50051 media.MediaService/SubmitJob
```

Відповідь:

```json
{
  "jobId": "970f9d1b-7af9-4491-88e0-9af7b669b005",
  "status": "QUEUED",
  "createdAt": "1796235773"
}
```

### Перевірити статус

Підставити свій `job_id`:

```powershell
grpcurl -plaintext -d '{\"job_id\":\"970f9d1b-7af9-4491-88e0-9af7b669b005\"}' localhost:50051 media.MediaService/GetJobStatus
```

Відповідь:

```json
{
  "jobId": "970f9d1b-7af9-4491-88e0-9af7b669b005",
  "status": "QUEUED",
  "progressPercent": 0
}
```

## Скріншот 2 — успішне створення завдання

![Створення завдання](screenshots/submit-job.png)

На скріншоті видно: клієнт відправив завдання, отримав `job_id`, а потім за цим `job_id` отримав статус `QUEUED` з прогресом `0%`.

## Скріншот 3 — перевірка помилок

![Помилки](screenshots/errors.png)

Сервер правильно реагує на неправильні дані:

- якість `150` — помилка `InvalidArgument`, бо дозволено тільки `1..100`;
- неіснуючий `job_id` — помилка `NotFound`.

## Які є методи

| Метод | Що приймає | Що повертає |
|---|---|---|
| `SubmitJob` | `client_id`, `filename`, `target_format`, `quality_level` | `job_id`, `status`, `created_at` |
| `GetJobStatus` | `job_id` | `job_id`, `status`, `progress_percent`, `completed_at` |

## Які поля є в завданні

| Поле | Що означає |
|---|---|
| `client_id` | Хто відправив завдання |
| `filename` | Назва файлу |
| `target_format` | У який формат конвертувати: `PNG`, `JPEG`, `WEBP`, `MP4` |
| `quality_level` | Якість від `1` до `100` |
| `job_id` | Унікальний номер завдання |
| `status` | Стан завдання, спочатку `QUEUED` |
| `progress_percent` | Скільки відсотків виконано |
| `created_at` | Коли завдання створено |
| `completed_at` | Коли завдання завершено (поки `0`) |

## Розбір коду простими словами

### 1. `proto/media.proto` — опис сервісу

Тут описано, які методи є в сервера й які дані вони приймають.

```proto
service MediaService {
  rpc SubmitJob(ProcessMediaRequest) returns (JobResponse);
  rpc GetJobStatus(GetJobStatusRequest) returns (JobStatusResponse);
}
```

Це як меню: клієнт бачить, які команди можна викликати.

```proto
enum MediaFormat {
  MEDIA_FORMAT_UNSPECIFIED = 0;
  MEDIA_FORMAT_PNG = 1;
  MEDIA_FORMAT_JPEG = 2;
  MEDIA_FORMAT_WEBP = 3;
  MEDIA_FORMAT_MP4 = 4;
}
```

`enum` — це список дозволених значень формату.

Після зміни `.proto` код `*.pb.go` треба згенерувати заново. У цій роботі він уже згенерований.

### 2. Структура `job` — одне завдання

```go
type job struct {
    ID              string
    ClientID        string
    Filename        string
    Format          pb.MediaFormat
    Quality         int32
    Status          string
    ProgressPercent int32
    CreatedAt       int64
    CompletedAt     int64
}
```

Це внутрішній запис сервера. Він зберігає все, що треба знати про завдання.

### 3. `mediaServer` — саме сервер

```go
type mediaServer struct {
    pb.UnimplementedMediaServiceServer
    mu   sync.RWMutex
    jobs map[string]*job
}
```

- `jobs` — таблиця завдань, де ключ — `job_id`.
- `mu` — «замок», щоб кілька запитів одночасно не зіпсували дані.

`pb.UnimplementedMediaServiceServer` потрібен, щоб сервер відповідав вимогам згенерованого коду.

### 4. `SubmitJob` — створення завдання

Спочатку перевіряються дані:

```go
if req.GetClientId() == "" || req.GetFilename() == "" {
    return nil, status.Error(codes.InvalidArgument, "client_id and filename are required")
}
```

Якщо чогось не вистачає — повертається помилка `InvalidArgument`.

Далі перевіряється формат і якість:

```go
if q := req.GetQualityLevel(); q < 1 || q > 100 {
    return nil, status.Errorf(codes.InvalidArgument, "quality_level must be in range 1..100, got %d", q)
}
```

Потім створюється завдання:

```go
j := &job{
    ID:        uuid.NewString(),
    ...
    Status:    "QUEUED",
    CreatedAt: time.Now().Unix(),
}
```

`uuid.NewString()` дає унікальний номер, наприклад `970f9d1b-...`.

Запис додається в таблицю під замком:

```go
s.mu.Lock()
s.jobs[j.ID] = j
s.mu.Unlock()
```

Наприкінці клієнту повертається `job_id`, статус і час створення.

### 5. `GetJobStatus` — перевірка статусу

Сервер шукає завдання за `job_id`:

```go
j, ok := s.jobs[req.GetJobId()]
```

Якщо не знайшов:

```go
return nil, status.Errorf(codes.NotFound, "job %q not found", req.GetJobId())
```

Якщо знайшов — повертає статус і прогрес.

### 6. `main` — запуск

```go
lis, err := net.Listen("tcp", addr)
```

Відкривається порт `50051`.

```go
srv := grpc.NewServer()
pb.RegisterMediaServiceServer(srv, newMediaServer())
reflection.Register(srv)
```

- `grpc.NewServer()` створює gRPC-сервер.
- `RegisterMediaServiceServer` підключає наші методи.
- `reflection.Register` дозволяє клієнтам накшталт `grpcurl` бачити список методів без окремих файлів.

```go
srv.Serve(lis)
```

## Висновок
Практична показує, як на Go зробити gRPC-сервіс: описати методи в `.proto`, згенерувати код, прийняти запит, перевірити дані, зберегти завдання й повернути статус. Сервер також коректно повертає зрозумілі помилки, якщо дані неправильні.
