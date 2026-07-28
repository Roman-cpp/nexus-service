# Nexus API

Полный справочник endpoint'ов сервиса. Base URL: `http://localhost:8080`.

Аутентификации нет. Все тела запросов и ответов — JSON (кроме загрузки/скачивания файлов).

## Сводка

| Метод | Путь | Описание |
|-------|------|----------|
| GET | `/health` | Проверка живости сервиса |
| POST | `/api/v1/clipboards` | Создать запись буфера обмена |
| GET | `/api/v1/clipboards` | Список записей |
| GET | `/api/v1/clipboards/{id}` | Получить запись |
| PUT | `/api/v1/clipboards/{id}` | Обновить запись |
| DELETE | `/api/v1/clipboards/{id}` | Удалить запись |
| POST | `/api/v1/files` | Загрузить файл |
| GET | `/api/v1/files` | Список файлов |
| GET | `/api/v1/files/dl/{token}` | Скачать файл по токену |
| GET | `/api/v1/files/preview/{token}` | Предпросмотр файла по токену |
| GET | `/api/v1/files/{id}` | Метаданные файла |
| DELETE | `/api/v1/files/{id}` | Удалить файл |
| POST | `/api/v1/bookmarks` | Создать закладку |
| GET | `/api/v1/bookmarks` | Список закладок (фильтры: группа, тег) |
| GET | `/api/v1/bookmarks/{id}` | Получить закладку |
| PUT | `/api/v1/bookmarks/{id}` | Обновить закладку |
| DELETE | `/api/v1/bookmarks/{id}` | Удалить закладку |
| POST | `/api/v1/bookmarks/groups` | Создать группу |
| GET | `/api/v1/bookmarks/groups` | Список групп |
| GET | `/api/v1/bookmarks/groups/{id}` | Получить группу |
| PUT | `/api/v1/bookmarks/groups/{id}` | Переименовать группу |
| DELETE | `/api/v1/bookmarks/groups/{id}` | Удалить группу |
| POST | `/api/v1/bookmarks/tags` | Создать тег |
| GET | `/api/v1/bookmarks/tags` | Список тегов |
| DELETE | `/api/v1/bookmarks/tags/{id}` | Удалить тег |

---

## Health

### GET /health

**Ответ `200 OK`**

```json
{"name": "nexus", "status": "ok"}
```

---

## Clipboard

Base path: `/api/v1/clipboards`

### Объект Clipboard

```json
{
  "id": "a1b2c3d4-e5f6-7890-abcd-ef1234567890",
  "message": "текст из буфера обмена",
  "created_at": "2026-07-09T10:00:00Z",
  "updated_at": "2026-07-09T10:00:00Z"
}
```

| Поле         | Тип    | Описание                    |
|--------------|--------|-----------------------------|
| `id`         | string | Идентификатор записи        |
| `message`    | string | Текст записи, непустой      |
| `created_at` | string | Дата создания (RFC3339)     |
| `updated_at` | string | Дата обновления (RFC3339)   |

### POST /api/v1/clipboards — создать запись

**Тело запроса**

```json
{"message": "текст"}
```

**Ответ `201 Created`** — `{"data": <Clipboard>}`.

```bash
curl -X POST http://localhost:8080/api/v1/clipboards \
  -H "Content-Type: application/json" \
  -d '{"message": "hello"}'
```

### GET /api/v1/clipboards — список записей

**Query параметры:**

| Параметр | Тип     | По умолчанию | Описание        |
|----------|---------|--------------|-----------------|
| `page`   | integer | `1`          | Номер страницы  |
| `limit`  | integer | `20`         | Размер страницы |

**Ответ `200 OK`**

```json
{
  "data": [ <Clipboard>, ... ],
  "pagination": {"total": 42, "page": 1, "limit": 20, "total_pages": 3}
}
```

### GET /api/v1/clipboards/{id} — получить запись

**Ответ `200 OK`** — объект Clipboard.

### PUT /api/v1/clipboards/{id} — обновить запись

**Тело запроса**

```json
{"message": "новый текст"}
```

**Ответ `200 OK`** — обновлённый объект Clipboard.

### DELETE /api/v1/clipboards/{id} — удалить запись

**Ответ `204 No Content`**

### Ошибки Clipboard

| HTTP статус | Условие                    |
|-------------|----------------------------|
| `400`       | Пустой `message`           |
| `404`       | Запись не найдена          |

---

## FileShare

Base path: `/api/v1/files`. Подробная спецификация — в [fileshare-api.md](fileshare-api.md).

### POST /api/v1/files — загрузить файл

`multipart/form-data`: `file` (обязательно, макс. 100 MB), `expires_at` (RFC3339), `max_downloads` (целое > 0).

**Ответ `201 Created`** — объект FileShare с публичным `token` для скачивания.

```bash
curl -X POST http://localhost:8080/api/v1/files \
  -F "file=@report.pdf" \
  -F "expires_at=2026-08-01T12:00:00Z" \
  -F "max_downloads=5"
```

### GET /api/v1/files — список файлов

Query: `page`, `limit`. **Ответ `200 OK`** — `{"data": [...], "pagination": {...}}`.

### GET /api/v1/files/dl/{token} — скачать файл

Публичный endpoint. **Ответ `200 OK`** — бинарное содержимое файла с `Content-Disposition: attachment`.

### GET /api/v1/files/preview/{token} — предпросмотр файла

Публичный endpoint. То же содержимое, но с `Content-Disposition: inline`, поддержкой `Range` и иммутабельным кешем; счётчик `downloads` не растёт. Отдаются только безопасные для inline типы (без HTML и SVG), остальное — `415`.

### GET /api/v1/files/{id} — метаданные файла

**Ответ `200 OK`** — объект FileShare.

### DELETE /api/v1/files/{id} — удалить файл

Удаляет метаданные и байты файла из хранилища. **Ответ `204 No Content`**.

### Ошибки FileShare

| HTTP статус | Условие                                     |
|-------------|---------------------------------------------|
| `400`       | Невалидное имя файла, неверный формат полей |
| `403`       | Лимит скачиваний исчерпан                   |
| `404`       | Файл не найден                              |
| `410 Gone`  | Срок жизни ссылки истёк                     |
| `413`       | Файл превышает 100 MB                       |
| `415`       | Предпросмотр для такого типа не поддерживается |

---

## Bookmarks

Base path: `/api/v1/bookmarks`

Менеджер закладок: ссылки, группы (одна на закладку) и теги (many-to-many).

### Объект Bookmark

```json
{
  "id": "e7c9975b-6865-a4a6-bfc4-ad3663c5c0cc",
  "url": "https://go.dev/doc",
  "title": "Go Docs",
  "description": "официальная документация",
  "group_id": "afce0941-55d3-d92b-4588-1296aab65df8",
  "tags": [
    {"id": "7e66320f-...", "name": "go", "created_at": "2026-07-09T10:00:00Z"}
  ],
  "created_at": "2026-07-09T10:00:00Z",
  "updated_at": "2026-07-09T10:00:00Z"
}
```

| Поле          | Тип     | Описание                                          |
|---------------|---------|---------------------------------------------------|
| `id`          | string  | Идентификатор закладки                            |
| `url`         | string  | Ссылка, только `http`/`https` с хостом            |
| `title`       | string  | Название, непустое                                |
| `description` | string  | Описание, может быть пустым                       |
| `group_id`    | string? | Идентификатор группы; отсутствует, если группы нет|
| `tags`        | array   | Теги закладки (объекты Tag), отсортированы по имени|
| `created_at`  | string  | Дата создания (RFC3339)                           |
| `updated_at`  | string  | Дата обновления (RFC3339)                         |

### Объект Group

```json
{
  "id": "afce0941-55d3-d92b-4588-1296aab65df8",
  "name": "Dev",
  "created_at": "2026-07-09T10:00:00Z",
  "updated_at": "2026-07-09T10:00:00Z"
}
```

Имя группы уникально.

### Объект Tag

```json
{
  "id": "7e66320f-a747-703d-6d15-9a49f0377839",
  "name": "go",
  "created_at": "2026-07-09T10:00:00Z"
}
```

Имя тега уникально и нормализуется: обрезаются пробелы, приводится к нижнему регистру (`" Go "` → `"go"`).

### POST /api/v1/bookmarks — создать закладку

**Тело запроса**

```json
{
  "url": "https://go.dev/doc",
  "title": "Go Docs",
  "description": "официальная документация",
  "group_id": "afce0941-55d3-d92b-4588-1296aab65df8",
  "tags": ["Go", "docs"]
}
```

| Поле          | Тип      | Обязательно | Описание                                            |
|---------------|----------|-------------|-----------------------------------------------------|
| `url`         | string   | да          | `http`/`https` URL                                  |
| `title`       | string   | да          | Непустое название                                   |
| `description` | string   | нет         | Описание                                            |
| `group_id`    | string   | нет         | Существующая группа; `null`/`""` — без группы       |
| `tags`        | string[] | нет         | Имена тегов; несуществующие создаются автоматически, дубликаты игнорируются |

**Ответ `201 Created`** — `{"data": <Bookmark>}`.

```bash
curl -X POST http://localhost:8080/api/v1/bookmarks \
  -H "Content-Type: application/json" \
  -d '{"url": "https://go.dev/doc", "title": "Go Docs", "tags": ["go", "docs"]}'
```

### GET /api/v1/bookmarks — список закладок

**Query параметры:**

| Параметр   | Тип     | По умолчанию | Описание                          |
|------------|---------|--------------|-----------------------------------|
| `page`     | integer | `1`          | Номер страницы                    |
| `limit`    | integer | `20`         | Размер страницы                   |
| `group_id` | string  | —            | Только закладки указанной группы  |
| `tag`      | string  | —            | Только закладки с указанным тегом (по имени) |

Фильтры комбинируются (AND). Сортировка — по дате создания, новые первыми.

**Ответ `200 OK`**

```json
{
  "data": [ <Bookmark>, ... ],
  "pagination": {"total": 42, "page": 1, "limit": 20, "total_pages": 3}
}
```

```bash
curl "http://localhost:8080/api/v1/bookmarks?tag=go&group_id=afce0941-55d3-d92b-4588-1296aab65df8"
```

### GET /api/v1/bookmarks/{id} — получить закладку

**Ответ `200 OK`** — объект Bookmark.

### PUT /api/v1/bookmarks/{id} — обновить закладку

Полная замена: тело как в `POST`, поля `group_id` и `tags` **перезаписываются** (отсутствующий `group_id` снимает группу, `tags` заменяет весь набор тегов).

**Ответ `200 OK`** — обновлённый объект Bookmark.

### DELETE /api/v1/bookmarks/{id} — удалить закладку

Удаляет закладку и её связи с тегами. Сами теги и группа остаются.

**Ответ `204 No Content`**

### POST /api/v1/bookmarks/groups — создать группу

**Тело запроса**

```json
{"name": "Dev"}
```

**Ответ `201 Created`** — `{"data": <Group>}`. Повтор имени — `409 Conflict`.

### GET /api/v1/bookmarks/groups — список групп

Без пагинации, отсортирован по имени.

**Ответ `200 OK`** — `{"data": [ <Group>, ... ]}`.

### GET /api/v1/bookmarks/groups/{id} — получить группу

**Ответ `200 OK`** — объект Group.

### PUT /api/v1/bookmarks/groups/{id} — переименовать группу

**Тело запроса**

```json
{"name": "Development"}
```

**Ответ `200 OK`** — обновлённый объект Group.

### DELETE /api/v1/bookmarks/groups/{id} — удалить группу

Закладки группы не удаляются — остаются без группы (`group_id` сбрасывается).

**Ответ `204 No Content`**

### POST /api/v1/bookmarks/tags — создать тег

**Тело запроса**

```json
{"name": "reading"}
```

Имя нормализуется. **Ответ `201 Created`** — `{"data": <Tag>}`. Повтор имени — `409 Conflict`.

### GET /api/v1/bookmarks/tags — список тегов

Без пагинации, отсортирован по имени.

**Ответ `200 OK`** — `{"data": [ <Tag>, ... ]}`.

### DELETE /api/v1/bookmarks/tags/{id} — удалить тег

Тег снимается со всех закладок, сами закладки не удаляются.

**Ответ `204 No Content`**

### Ошибки Bookmarks

| HTTP статус | Условие                                                        |
|-------------|----------------------------------------------------------------|
| `400`       | Невалидный `url` (не http/https), пустой `title` или `name`    |
| `404`       | Закладка/группа/тег не найдены (в т.ч. `group_id` несуществующей группы при создании/обновлении закладки) |
| `409`       | Имя группы или тега уже занято                                 |

---

## Формат ошибок

Все ошибки возвращаются в едином формате:

```json
{
  "code": "Not Found",
  "message": "bookmark not found"
}
```

`500 Internal Server Error` возможен на любом endpoint при внутренней ошибке сервера.
