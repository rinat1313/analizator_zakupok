# Инструкция интегратора: analizator_zakupok + LM Studio

Кратко: **правила оценки** правятся в YAML-чек-листах, **общие промпты** — в `configs/prompts/`, **адрес LM Studio** — в `configs/lm_studio.yaml`.

---

## 1. Где что настраивать (карта)

| Что нужно | Где править | Нужен ли рестарт |
|-----------|-------------|------------------|
| Правила оценки (пункты, вопросы, keywords) | `configs/checklists/*.yaml` | нет*, volume `./configs` уже смонтирован |
| System-промпт «как отвечать» для пункта | `configs/prompts/item_system.txt` | нет* |
| System-промпт итога (participate/caution/skip) | `configs/prompts/synthesize_system.txt` | нет* |
| URL и модель LM Studio | `configs/lm_studio.yaml` (`endpoints[0]`) | да (рестарт процесса/контейнера) |
| Лог запуска | `logs/boot-*.log` и `GET /api/v1/logs/startup` | пишется при старте |
| Загрузка модели, порт, LAN | **приложение LM Studio** на ПК с GPU | — |

\* при `docker compose` с volume `./configs:/app/configs:ro` — достаточно сохранить файл; сервис читает чек-лист на каждый запрос. Промпты кэшируются в памяти процесса — после правки `configs/prompts/` сделайте `docker compose restart analizator`.

---

## 2. Настройка LM Studio (на машине с моделью)

1. Установите [LM Studio](https://lmstudio.ai), скачайте подходящую модель (чат, лучше ≥7B с нормальным JSON).
2. Загрузите модель в чат (Load).
3. Вкладка **Developer** (или Local Server):
   - **Start Server**
   - порт по умолчанию **1234**
   - включите **Serve on Local Network** / bind `0.0.0.0` (чтобы другие ПК в LAN видели сервер)
4. Скопируйте **идентификатор модели** из LM Studio (поле Model) — его кладёте в `configs/lm_studio.yaml` (`model`).
5. Проверка с любого ПК в сети:

```bash
curl http://<IP-машины-с-LM>:1234/v1/models
```

Должен вернуться JSON со списком моделей. Если таймаут — фаервол / Serve on Local Network выключен.

**Важно:** в UI LM Studio отдельный «промпт системы» для нашего сервиса **не нужен**. Сервис сам шлёт `system` + `user` в `/v1/chat/completions`. В LM Studio достаточно: сервер запущен + модель загружена.

---

## 3. Подключение микросервиса к LM Studio в LAN

Правится **живая** строка `endpoints[0].base_url` в `configs/lm_studio.yaml`, не комментарий. После правки — рестарт процесса/контейнера.

### Вариант A — analizator на том же ПК, что LM Studio

В `configs/lm_studio.yaml`:

```yaml
endpoints:
  - base_url: http://127.0.0.1:1234/v1
    api_key: lm-studio
    model: <id из LM Studio>
    name: local
```

```bash
cp .env.example .env
go run ./cmd/analizator
# или: docker compose up -d --build
```

В Docker loopback (`127.0.0.1` / `localhost` / `::1`) в yaml подменяется на `host.docker.internal`. На Docker Desktop это host-gateway **`192.168.65.254`** (адрес VM-хоста Docker, не IP машины с LLM в LAN). `127.0.0.1` внутри контейнера — не хост. Core ходит в анализатор по `ANALIZATOR_URL=http://analizator:8088`.

### Вариант B — LM Studio на другом ПК в локальной сети (рекомендуется для «сервер с GPU»)

1. Узнайте IP ПК с LM Studio, например `192.168.1.50`.
2. В LM Studio включите Serve on Local Network.
3. В `configs/lm_studio.yaml` замените **живую** строку `base_url` (не комментарий) на этот адрес:

```yaml
endpoints:
  - base_url: http://192.168.1.50:1234/v1
    api_key: lm-studio
    model: <id из LM Studio>
    name: lan
```

4. Перезапустите анализатор (`docker compose restart analizator` или заново `go run`).

LAN-адрес **не** переписывается. Кнопка анализа / `POST /api/v1/analyze` ходит на `effective_base_url` из yaml, **не** на `host.docker.internal`.

Или без yaml — fallback через окружение (только если файла нет или `base_url` пустой; env не побеждает непустой yaml):

```bash
export LM_STUDIO_BASE_URL=http://192.168.1.50:1234/v1
export LM_STUDIO_MODEL=ваш-model-id
export TENDERS_ROOT=/path/to/ZakupkiParser/DataCode/result
go run ./cmd/analizator
```

### Проверка связи

```bash
curl -s http://127.0.0.1:8088/health
curl -s 'http://127.0.0.1:8088/health?lm=1'
curl -sS http://127.0.0.1:8088/api/v1/logs/startup
```

В boot-логе одна строка `lm source=… file=… read=… endpoints=… parse_error=… raw_base_url=… effective_base_url=… rewritten=… in_docker=…`. В `health` поле `lm_base_url` должно совпадать с `effective_base_url` (в Docker для loopback будет `host.docker.internal`; для LAN в yaml — тот же LAN). С `?lm=1` ожидайте `"lm_studio":"ok"`. Если `"unavailable"` — смотрите `lm_studio_error`, URL и фаервол.

### Логи запуска (куда смотреть)

При старте сервис пишет, какой yaml прочитан, `raw_base_url` / `effective_base_url`, был ли rewrite, и результат `GET {url}/models`. Хранятся **последние 5** файлов `boot-*.log`.

С хоста (этот репозиторий + `docker compose`):

```bash
ls -lt logs/boot-*.log
cat logs/$(ls -t logs/boot-*.log | head -1)
curl -sS http://127.0.0.1:8088/api/v1/logs/startup
```

В контейнере **нет SSH**. Зайти так:

```bash
docker compose ps
docker compose exec analizator sh
ls -lt /app/logs
cat $(ls -t /app/logs/boot-*.log | head -1)
exit
```

Или без shell: `docker compose logs analizator` (тот же текст в stdout).

Если поднимаете **весь проект** (zakupki-platform), их compose может **не** монтировать `configs/lm_studio.yaml` и `./logs`. Тогда в контейнере будет образный `127.0.0.1` → rewrite на `host.docker.internal` (`192.168.65.254` = Docker Desktop host-gateway, не LAN LLM). Имя контейнера смотрите через `docker ps`; вход: `docker exec -it <имя> sh`.

---

## 4. Куда добавлять правила оценки (чек-листы)

Файл: `configs/checklists/<имя>.yaml`

Пример нового правила — пункт в `items:`:

```yaml
  - id: my_rule
    title: Краткое название правила
    description: Зачем проверяем
    prompt: >
      Конкретная инструкция модели по этому пункту.
      Что искать, что считать fail/warn.
    keywords: [ключ1, ключ2, нмцк]   # по ним выбираются куски текста
    max_chunks: 4
    weight: 1.0
```

- **`prompt`** — главное место «правил для пункта»: модель получает его как инструкцию вместе с фрагментами документов.
- **`keywords`** — не промпт, а отбор кусков большого текста (чтобы в LM Studio не слать весь том).
- Свой файл, например `configs/checklists/stroyka.yaml`, затем в запросе: `"checklist_id":"stroyka"` или `DEFAULT_CHECKLIST=stroyka`.

Готовые наборы: `default.yaml` (полный), `quick.yaml` (скрининг).

---

## 5. Куда класть общий промпт для LM Studio

Папка: `configs/prompts/`

| Файл | Роль |
|------|------|
| `item_system.txt` | System-роль на **каждый пункт** чек-листа (формат JSON, роль эксперта) |
| `synthesize_system.txt` | System-роль на **итоговую** рекомендацию |

Промпт пункта из YAML (`items[].prompt`) **дополняет** `item_system.txt`, а не заменяет его.

Меняйте тексты осторожно: сервис ждёт **строго JSON** в ответе модели. Если сломать схему — статусы/score могут стать `unknown`.

---

## 6. Типовой поток интегратора

```
ZakupkiParser → DataCode/result/{reg}/ (valid_info + valid_doc)
        ↓
analizator POST /api/v1/analyze {"reg_number":"...","checklist_id":"default"}
        ↓
chunking → LM Studio (по пунктам) → синтез
        ↓
result/{reg}/analysis/analysis.json  (+ optional PostgreSQL)
```

Пример вызова:

```bash
curl -s -X POST http://127.0.0.1:8088/api/v1/analyze \
  -H 'Content-Type: application/json' \
  -d '{"reg_number":"0334500000125000001","checklist_id":"default"}'
```

Произвольный текст без парсера:

```bash
curl -s -X POST http://127.0.0.1:8088/api/v1/analyze \
  -H 'Content-Type: application/json' \
  -d '{"checklist_id":"quick","text":"... текст извещения ..."}'
```

Совместно с парсером (из ZakupkiParser):

```bash
go run ./cmd/parser -limit 1 -analyze-url http://127.0.0.1:8088
```

---

## 7. Чеклист приёмочного теста

1. `curl http://<lm-ip>:1234/v1/models` → OK  
2. `curl http://127.0.0.1:8088/health` → `lm_studio: ok`  
3. Есть папка тендера с `valid_info/` или передан `text`  
4. `POST /api/v1/analyze` → `status: completed`  
5. Появился файл `analysis/analysis.json` с `recommendation` и `items`

---

## 8. Частые проблемы

| Симптом | Что проверить |
|---------|----------------|
| `lm_studio unavailable` | сервер в LM Studio, IP, порт 1234, Serve on Local Network, фаервол |
| пустой/кривой JSON от модели | другая модель; упростить промпт; снизить temperature (`LM_TEMPERATURE=0.1`) |
| анализ долго / OOM | уменьшить `PAGE_CHARS`, `DOSE_PAGES`, `CONTEXT_BUDGET_CHARS` |
| `LLM занята` / HTTP 409 | уже идёт другой анализ — режим single exclusive (1 процесс на LLM) |
| «тендер не найден» | `TENDERS_ROOT` указывает на `DataCode/result` парсера |
| правила не применились | неверный `checklist_id`; опечатка в имени файла YAML |

---

## 9. Переменные окружения (минимум)

```env
# URL LLM задаётся в configs/lm_studio.yaml; эти переменные — только fallback
# LM_STUDIO_BASE_URL=http://192.168.1.50:1234/v1
# LM_STUDIO_MODEL=<id модели>
TENDERS_ROOT=/path/to/DataCode/result
CHECKLISTS_DIR=configs/checklists
PROMPTS_DIR=configs/prompts
DEFAULT_CHECKLIST=default
```

---

## 10. Связка с Zakupki Platform / UI «Поисковики»

Поток UI (gateway searchers → search → core → analizator):

1. Пользователь выбирает **настройку поиска** и включает `auto_ai` на неё.
2. Поиск кладёт тендеры в core (`search_config_id`).
3. Core обрабатывает документы; когда есть `text_content`, шлёт в analizator.
4. Analizator упаковывает документы под **≤31000 токенов** входа (hard **32000**):
   - если карточка + все файлы + system/user влезают — **один** запрос в LLM;
   - иначе режет **по файлам** (целые документы в срезе; слишком большой файл дробится);
   - `phase=queued` → `prepare` → `dose` → `synthesize` → `done`.

Тело от core:

```json
{
  "reg_number": "…",
  "text": "корпус карточки + ### Документ: …",
  "title": "…",
  "checklist_id": "<ai_config uuid>",
  "config_id": "<alias>",
  "config_name": "…",
  "system_prompt": "…",
  "user_prompt": "…",
  "rules": "…"
}
```

Ответ для UI pills (`Да` / `Нет` / `С оговорками`):

- `recommendation`: `participate|caution|skip|unknown`
- `summary`: начинается с `Да:` / `Нет:` / `С оговорками:`
- `risks`, `actions`, `items` — всегда массивы (не `null`)
- прогресс: `GET /api/v1/analyze/progress/{reg}` → `percent`, `phase` (core пишет в `ai_pct`)

