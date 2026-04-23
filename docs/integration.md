# Интеграция с другими микросервисами

---

## Сетевой адрес

В пределах Docker-сети:

```
http://shop-service:8100
```

Снаружи (локальная разработка):

```
http://localhost:8100
```

---

## Health Check

Используйте для liveness/readiness probe:

```
GET http://shop-service:8100/health
→ 200 OK
```

---

## Примеры запросов

### Получить список товаров

```bash
curl http://shop-service:8100/api/v1/products?page=1&limit=20
```

### Получить товар по ID

```bash
curl http://shop-service:8100/api/v1/products/prod-550e8400-e29b-41d4-a716-446655440000
```

### Создать товар

```bash
curl -X POST http://shop-service:8100/api/v1/products \
  -H "Content-Type: application/json" \
  -d '{"name": "Товар", "price": 9900}'
```

---

## Аутентификация

Сервис **не имеет аутентификации**. Если требуется — добавить middleware в `internal/router/`.

---

## Межсервисное взаимодействие

| Протокол | Статус |
|---------|--------|
| REST HTTP | ✅ Реализован |
| gRPC | ❌ Не реализован |
| Message Queue (Kafka/RabbitMQ) | ❌ Не реализован |

---

## Observability

Зависимости OpenTelemetry подключены в `go.mod`, но экспортёр не настроен. Для подключения трейсинга достаточно добавить инициализацию провайдера в `cmd/shop-service/main.go`.

---

## Домен данных, доступный через API

| Сущность | Доступна через API | Описание |
|---------|-------------------|----------|
| Product | ✅ | Товары с ценой и остатком |
| Category | ❌ | Только внутренняя модель |
| Order | ❌ | Только внутренняя модель |
| User | ❌ | Только внутренняя модель |
