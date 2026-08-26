# analizator_zakupok

AI-ассистент анализа госзакупок для [ZakupkiParser](https://github.com/rinat1313/ZakupkiParser).

Микросервис на **Go**: читает сохранённые данные тендера (карточка + `valid_doc/*.txt`), подаёт текст в **LM Studio** частями (chunking), сверяет с **чек-листами** и пишет результат в раздел **`analysis/`** тендера (и опционально в PostgreSQL).

## Возможности

- REST API: анализ по `reg_number` или произвольному тексту
- Нарезка больших документов на перекрывающиеся фрагменты
- Отбор релевантных кусков по keywords пункта чек-листа
- Map → Reduce: анализ пунктов → итоговая рекомендация
- Сохранение в `result/{reg}/analysis/analysis.json` (+ дубль в `valid_info/`)
- Опциональная запись в СУБД (`tender_analyses`)
- Docker / docker-compose, совместный запуск с парсером

## Быстрый старт

> Для интегратора: пошаговая инструкция LAN + чек-листы + промпты — [`docs/INTEGRATOR.md`](docs/INTEGRATOR.md).

```bash
# 1) LM Studio: Local Server на :1234 (для LAN — Serve on Local Network)
# 2) URL и модель — в configs/lm_studio.yaml (после правки нужен рестарт)
# 3) опционально .env для TENDERS_ROOT и прочих настроек
cp .env.example .env

export TENDERS_ROOT=/path/to/ZakupkiParser/DataCode/result
go run ./cmd/analizator
```

```bash
# анализ тендера из папки парсера
curl -s -X POST http://127.0.0.1:8088/api/v1/analyze \
  -H 'Content-Type: application/json' \
  -d '{"reg_number":"0334500000125000001","checklist_id":"default"}'

# анализ произвольного текста
curl -s -X POST http://127.0.0.1:8088/api/v1/analyze \
  -H 'Content-Type: application/json' \
  -d '{"text":"Извещение: поставка бумаги А4, НМЦК 500000 руб...","checklist_id":"quick"}'

# результат
curl -s http://127.0.0.1:8088/api/v1/analysis/0334500000125000001
```

## Docker

```bash
docker compose up -d --build
```

Сервис слушает `:8088`. Каталог тендеров — volume `tenders_data` (или смонтируйте `../DataCode/result`).

Адрес LM Studio — живая строка `endpoints[0].base_url` в `configs/lm_studio.yaml` (не комментарий). Compose монтирует `./configs:/app/configs:ro`; `LM_STUDIO_BASE_URL` не побеждает непустой yaml. В Docker loopback (`127.0.0.1` / `localhost` / `::1`) подменяется на `host.docker.internal` (Docker Desktop host-gateway **`192.168.65.254`** — это не IP LLM в LAN). LAN-адрес не переписывается: кнопка анализа / `POST /api/v1/analyze` ходит на `effective_base_url`, а не на `host.docker.internal`. После правки yaml: `docker compose restart analizator`.

Проверка: boot-лог (`lm source=… file=… read=… endpoints=… parse_error=… raw_base_url=… effective_base_url=… rewritten=… in_docker=…`), `GET /health`, `GET /health?lm=1`, `GET /api/v1/logs/startup`. С хоста: `curl -sS http://127.0.0.1:8088/api/v1/logs/startup` или `cat logs/$(ls -t logs/boot-*.log | head -1)`. В контейнер **без SSH**: `docker compose exec analizator sh`, файлы в `/app/logs`. Если «весь проект» (zakupki-platform) не монтирует `./configs`, в образе останется дефолтный `127.0.0.1` → rewrite на `host.docker.internal`.

## Совместно с ZakupkiParser

Рекомендуемый запуск всего стека — из оркестратора **[zakupki-platform](https://github.com/rinat1313/zakupki-platform)**:

```bash
cd ../zakupki-platform
export LM_STUDIO_MODEL=<id>
make up-ai
```

Legacy: совместный compose ещё есть в [ZakupkiParser PR #1](https://github.com/rinat1313/ZakupkiParser/pull/1).

```bash
git clone https://github.com/rinat1313/ZakupkiParser.git
cd ZakupkiParser
git fetch origin pull/1/head:stack && git checkout stack

# LM Studio Local Server :1234, модель загружена
export LM_STUDIO_MODEL=<id-модели>
docker compose up -d --build
docker compose run --rm parser -limit 1 -analyze-url http://analizator:8088
```

Анализ уже выгруженного тендера:

```bash
curl -X POST http://127.0.0.1:8088/api/v1/analyze \
  -H 'Content-Type: application/json' \
  -d '{"reg_number":"<номер>"}'
```

## Структура данных тендера

```
result/{regNumber}/
  valid_info/     # tender.json, customer.json, export.json, …
  valid_doc/      # .txt для LLM
  analysis/       # ← раздел анализа
    analysis.json
  valid_info/analysis.json  # дубль для удобства
```

Пример `analysis.json`:

```json
{
  "reg_number": "…",
  "status": "completed",
  "checklist_id": "default",
  "recommendation": "caution",
  "score": 0.62,
  "summary": "…",
  "items": [ { "id": "nmck_and_finance", "status": "warn", "findings": "…" } ],
  "risks": ["…"],
  "actions": ["…"],
  "chunks_total": 28,
  "chunks_used": 12
}
```

## Чек-листы

YAML в `configs/checklists/`:

| Файл | Назначение |
|------|------------|
| `default.yaml` | Полный разбор (предмет, НМЦК, сроки, требования, документы, риски) |
| `quick.yaml` | Быстрый скрининг |

Свой чек-лист: положите `configs/checklists/my.yaml` и передайте `"checklist_id":"my"`.

## Промпты LM Studio

Тексты system-ролей (без правки Go-кода):

- `configs/prompts/item_system.txt` — анализ пункта чек-листа  
- `configs/prompts/synthesize_system.txt` — итоговая рекомендация  

Инструкция: [`docs/INTEGRATOR.md`](docs/INTEGRATOR.md).

## Переменные окружения

| Переменная | По умолчанию | Смысл |
|------------|--------------|--------|
| `HTTP_ADDR` | `:8088` | bind |
| `TENDERS_ROOT` | `/data/tenders` | корень `result/` парсера |
| `LM_STUDIO_BASE_URL` | fallback, если yaml пустой | OpenAI-compatible LM Studio; основной URL — `configs/lm_studio.yaml` |
| `LM_STUDIO_MODEL` | `local-model` | id модели в LM Studio |
| `LM_STUDIO_API_KEY` | `lm-studio` | любой непустой ключ |
| `CHUNK_SIZE` | `3500` | размер куска (руны) |
| `CHUNK_OVERLAP` | `250` | перекрытие |
| `MAX_CHUNKS` | `40` | потолок кусков на тендер |
| `TOKEN_BUDGET_SAFE` | `31000` | целевой потолок входных токенов (system+user+docs) |
| `TOKEN_BUDGET_HARD` | `32000` | абсолютный запрет: в LLM не уходит больше |
| `CHECKLISTS_DIR` | `configs/checklists` | каталог YAML чек-листов |
| `PROMPTS_DIR` | `configs/prompts` | system-промпты для LM Studio |
| `DEFAULT_CHECKLIST` | `default` | чек-лист по умолчанию |
| `DATABASE_URL` | _(пусто)_ | PostgreSQL DSN (опционально) |

## API

Интерактивная документация (Swagger UI): [http://127.0.0.1:8088/swagger/](http://127.0.0.1:8088/swagger/)  
Спецификация OpenAPI 3.0: [`docs/openapi.yaml`](docs/openapi.yaml) → `GET /openapi.yaml`

| Метод | Путь | Описание |
|-------|------|----------|
| `GET` | `/health` | liveness (+ `?lm=1` — ping LM Studio) |
| `GET` | `/api/v1/checklists` | список чек-листов |
| `POST` | `/api/v1/analyze` | запуск анализа (очередь на 1 LLM; промпты из UI/core) |
| `GET` | `/api/v1/analyze/progress/{reg}` | прогресс дозированного анализа |
| `GET` | `/api/v1/analysis/{reg}` | получить сохранённый анализ |
| `GET` | `/api/v1/lm/pool` | статус пула LM Studio |
| `GET` | `/api/v1/logs/startup` | лог текущего запуска (yaml URL, probe LM Studio) |
| `POST` | `/api/v1/lm/smoke` | smoke-тест вызова LM |
| `GET` | `/swagger/` | Swagger UI |
| `GET` | `/openapi.yaml` | OpenAPI спецификация |

## Platform (каталог + UI)

В [ZakupkiParser `platform/`](https://github.com/rinat1313/ZakupkiParser) API может вызывать этот сервис:

```bash
export ANALIZATOR_URL=http://127.0.0.1:8088
# platform API: POST /api/v1/tenders/{id}/analyze
```

Compose profile `ai` в `ZakupkiParser/platform` поднимает analizator рядом с каталогом (см. `platform/docs/HANDOFF.md`).

## Разработка

```bash
go test ./...
go build -o bin/analizator ./cmd/analizator
```

## Связь с ZakupkiParser

Этот репозиторий — отдельный модуль. Интеграция с парсером (общий `docker-compose`, флаг `-analyze-url`, создание `analysis/` при выгрузке) живёт в [ZakupkiParser](https://github.com/rinat1313/ZakupkiParser) (PR/ветка `cursor/analizator-zakupok-e602`).

Каталог тендеров монтируйте из парсера, например:

```bash
# рядом с клоном ZakupkiParser:
export TENDERS_ROOT=../ZakupkiParser/DataCode/result
```
