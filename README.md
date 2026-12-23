# Pizzaro Catalog Service

Сервис каталога Pizzaro отвечает за разделы меню, товары, варианты размеров и добавки. При переносе из монолита сохраняем интерфейсы `/api/menu-section` и `/api/menu-product`.

## Структура

| Путь | Назначение |
| --- | --- |
| [cmd/api](cmd/api/main.go) | Подключение PostgreSQL, регистрация маршрутов и запуск HTTP-сервера |
| [internal/server](internal/server) | Защита API сервисным ключом, обработчики доступности и готовности |
| [internal/catalog](internal/catalog) | Разделы меню, товары, варианты и добавки |
| [migrations](migrations) | SQL для создания и изменения схемы PostgreSQL |

## Запуск

Из корня репозитория с Go 1.24 и PostgreSQL. Задайте переменные окружения `DATABASE_URL` и `SERVICE_TOKEN`. Для пустой базы один раз примените начальную миграцию.

```sh
psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -1 -f migrations/001_init.sql
go run ./cmd/api
```

Сервер слушает порт 8080. Для запросов к `/api/` передавайте заголовок `Authorization: Bearer <SERVICE_TOKEN>`. Маршрут `GET /health` проверяет HTTP-сервер, а `GET /ready` — соединение с PostgreSQL.

## Сборка контейнера

```sh
docker build -t pizzaro/catalog-service:local .
```
