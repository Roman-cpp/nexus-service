# FileShare API

Base path: `/api/v1/files`

## Объект FileShare

```json
{
  "id": "a1b2c3d4-e5f6-7890-abcd-ef1234567890",
  "file_name": "report.pdf",
  "size": 204800,
  "content_type": "application/pdf",
  "token": "3f8a1c2e9d4b7a6f0e5c2d1b8a9f4e3c",
  "expires_at": "2026-05-01T12:00:00Z",
  "max_downloads": 5,
  "downloads": 2,
  "created_at": "2026-04-30T10:00:00Z"
}
```

| Поле           | Тип      | Описание                                        |
|----------------|----------|-------------------------------------------------|
| `id`           | string   | Внутренний идентификатор                        |
| `file_name`    | string   | Оригинальное имя файла                          |
| `size`         | integer  | Размер в байтах (макс. 100 MB)                  |
| `content_type` | string   | MIME-тип файла                                  |
| `token`        | string   | Публичный токен для скачивания                  |
| `expires_at`   | string?  | Срок жизни ссылки (RFC3339), `null` = бессрочно |
| `max_downloads`| integer? | Лимит скачиваний, `null` = без лимита           |
| `downloads`    | integer  | Количество скачиваний                           |
| `created_at`   | string   | Дата загрузки (RFC3339)                         |

---

## Endpoints

### POST /api/v1/files — загрузить файл

**Content-Type:** `multipart/form-data`

| Поле            | Тип    | Обязательно | Описание                                |
|-----------------|--------|-------------|-----------------------------------------|
| `file`          | file   | да          | Файл (макс. 100 MB)                     |
| `expires_at`    | string | нет         | Дата истечения ссылки (RFC3339)         |
| `max_downloads` | string | нет         | Целое число > 0, лимит скачиваний       |

**Ответ `201 Created`**

```json
{
  "id": "a1b2c3d4-e5f6-7890-abcd-ef1234567890",
  "file_name": "report.pdf",
  "size": 204800,
  "content_type": "application/pdf",
  "token": "3f8a1c2e9d4b7a6f0e5c2d1b8a9f4e3c",
  "expires_at": "2026-05-01T12:00:00Z",
  "max_downloads": 5,
  "downloads": 0,
  "created_at": "2026-04-30T10:00:00Z"
}
```

**Пример:**

```bash
curl -X POST http://localhost:8080/api/v1/files \
  -F "file=@report.pdf" \
  -F "expires_at=2026-05-01T12:00:00Z" \
  -F "max_downloads=5"
```

---

### GET /api/v1/files/dl/{token} — скачать файл

Публичный endpoint. Скачивает файл по токену из объекта `FileShare`.

**URL параметры:**

| Параметр | Описание                   |
|----------|----------------------------|
| `token`  | Значение поля `token`      |

**Ответ `200 OK`**

```
Content-Type: application/pdf
Content-Disposition: attachment; filename="report.pdf"; filename*=UTF-8''report.pdf
Content-Length: 204800

<binary data>
```

Имя файла отдаётся двумя параметрами (RFC 6266): `filename` в ASCII для
старых клиентов и `filename*` с процентным кодированием — по нему имя с
кириллицей или спецсимволами переживает заголовок. Читать нужно `filename*`.

**Пример:**

```bash
curl -OJ http://localhost:8080/api/v1/files/dl/3f8a1c2e9d4b7a6f0e5c2d1b8a9f4e3c
```

---

### GET /api/v1/files/preview/{token} — предпросмотр файла

Публичный endpoint. То же содержимое, что и у `dl`, но для показа в браузере:
`Content-Disposition: inline`, поддержка `Range` и иммутабельный кеш.
**Скачиванием не считается** — счётчик `downloads` не растёт и `max_downloads`
не сгорает. Сам лимит при этом проверяется: просмотр — тоже распространение
содержимого.

**URL параметры:**

| Параметр | Описание              |
|----------|-----------------------|
| `token`  | Значение поля `token` |

**Ответ `200 OK`** (или `206 Partial Content` на запрос с `Range`)

```
Content-Type: application/pdf
Content-Disposition: inline; filename="report.pdf"; filename*=UTF-8''report.pdf
X-Content-Type-Options: nosniff
Cache-Control: private, max-age=31536000, immutable
ETag: "3f8a1c2e9d4b7a6f0e5c2d1b8a9f4e3c"
Accept-Ranges: bytes

<binary data>
```

`206` приходит на **любой** валидный `Range`, даже когда диапазон покрывает
файл целиком, — судить об усечении нужно по `Content-Range`, а не по статусу.

**Поддерживаемые типы.** Inline отдаются только заведомо безопасные типы:

| Категория | Типы                                                              |
|-----------|-------------------------------------------------------------------|
| Картинки  | `image/png`, `image/jpeg`, `image/gif`, `image/webp`, `image/avif`, `image/bmp` |
| Документы | `application/pdf`                                                 |
| Текст     | `text/plain`, `text/markdown`                                     |
| Видео     | `video/mp4`, `video/webm`                                         |
| Аудио     | `audio/mpeg`, `audio/ogg`, `audio/wav`                            |

Всё остальное — `415`. `image/svg+xml` и `text/html` в списке отсутствуют
намеренно: inline + пользовательская загрузка на origin API = stored XSS.

Если при загрузке браузер прислал пустой тип или `application/octet-stream`,
тип восстанавливается по расширению имени файла — но только до записи из
таблицы выше. Заявленный `text/html` расширением `.png` не «исправляется».

**Пример:**

```bash
curl -H 'Range: bytes=0-1023' \
  http://localhost:8080/api/v1/files/preview/3f8a1c2e9d4b7a6f0e5c2d1b8a9f4e3c
```

---

### GET /api/v1/files — список файлов

**Query параметры:**

| Параметр | Тип     | По умолчанию | Описание       |
|----------|---------|-------------|----------------|
| `page`   | integer | `1`         | Номер страницы |
| `limit`  | integer | `20`        | Размер страницы|

**Ответ `200 OK`**

```json
{
  "data": [
    {
      "id": "a1b2c3d4-e5f6-7890-abcd-ef1234567890",
      "file_name": "report.pdf",
      "size": 204800,
      "content_type": "application/pdf",
      "token": "3f8a1c2e9d4b7a6f0e5c2d1b8a9f4e3c",
      "downloads": 2,
      "created_at": "2026-04-30T10:00:00Z"
    }
  ],
  "pagination": {
    "total": 42,
    "page": 1,
    "limit": 20,
    "total_pages": 3
  }
}
```

---

### GET /api/v1/files/archive — скачать всё одним ZIP

Требует владельца (те же куки, что и у остальных не-`dl`/`preview` endpoint'ов
файлов). Архивирует все файлы владельца во всех каталогах разом — не только
текущий каталог. Путь внутри архива повторяет дерево каталогов (`Папка/Подпапка/файл.pdf`);
файлы вне каталога лежат в корне архива. Два файла с одинаковым именем в
одной папке — такое допустимо, ФС каталогам не запрещает — получают в
архиве суффикс `(2)`, `(3)` и т.д.

Файл, который не удалось прочитать с диска (запись в БД осталась, а байтов
нет), молча пропускается — архивирование остальных файлов не прерывается.

**Ответ `200 OK`**

```
Content-Type: application/zip
Content-Disposition: attachment; filename="files-2026-04-30.zip"; filename*=UTF-8''files-2026-04-30.zip

<zip data>
```

`Content-Length` не указывается: итоговый размер архива заранее неизвестен —
он собирается потоково, файл за файлом, а не буферизуется целиком.

**Пример:**

```bash
curl -OJ http://localhost:8080/api/v1/files/archive
```

---

### GET /api/v1/files/{id} — метаданные файла

**URL параметры:**

| Параметр | Описание              |
|----------|-----------------------|
| `id`     | Идентификатор файла   |

**Ответ `200 OK`** — объект FileShare.

---

### DELETE /api/v1/files/{id} — удалить файл

Удаляет метаданные и байты файла из хранилища.

**URL параметры:**

| Параметр | Описание              |
|----------|-----------------------|
| `id`     | Идентификатор файла   |

**Ответ `204 No Content`**

---

## Ошибки

Полный контракт конверта — в [response-format.md](../../../docs/architecture/api/response-format.md)
и [api.md, §«Формат ответа»](api.md). Здесь — только коды, специфичные для файлов:

```json
{
  "error": { "code": "NOT_FOUND", "message": "fileshare: not found" },
  "meta": { "request_id": "5e413dd5...", "timestamp": "2026-09-06T12:56:38Z" }
}
```

| HTTP статус | `error.code`             | Условие                                      |
|-------------|---------------------------|----------------------------------------------|
| `400`       | `VALIDATION_ERROR`        | Невалидное имя файла, неверный формат полей  |
| `403`       | `FORBIDDEN`               | Лимит скачиваний исчерпан                    |
| `404`       | `NOT_FOUND`               | Файл не найден                               |
| `410`       | `GONE`                    | Срок жизни ссылки истёк                      |
| `413`       | `PAYLOAD_TOO_LARGE`       | Файл превышает 100 MB                        |
| `415`       | `UNSUPPORTED_MEDIA_TYPE`  | Предпросмотр для такого типа не поддерживается |
| `500`       | `INTERNAL_ERROR`          | Внутренняя ошибка сервера                    |
