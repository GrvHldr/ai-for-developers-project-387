# Календарь звонков


[![hexlet-check](https://github.com/GrvHldr/ai-for-developers-project-387/actions/workflows/hexlet-check.yml/badge.svg)](https://github.com/GrvHldr/ai-for-developers-project-387/actions)
[![check](https://github.com/GrvHldr/ai-for-developers-project-387/actions/workflows/check.yml/badge.svg)](https://github.com/GrvHldr/ai-for-developers-project-387/actions/workflows/check.yml)

Разработайте совместно с ИИ сервис для бронирования календаря

Учебный проект Хекслета: https://ru.hexlet.io/programs/ai-for-developers
Как это должно работать: https://files.hexlet.app/a/2ipc5m

## Стек

- Backend: golang
- Frontend: TypeScript + Vite
- UI: shadcn/ui
- Работа с API состоит из TypeSpec-контракта, сгенерированной OpenAPI-спецификации и клиентского SDK для frontend

## Описание проекта
«Запись на звонок» это упрощённый сервис бронирования времени по календарю
В этом сервисе владелец публикует доступное время для встреч, а другой пользователь выбирает свободный слот и записывается на звонок.
В проекте нет авторизации, личных кабинетов и интеграций с внешними календарями.
Все данные хранятся в оперативной памяти и при перезапуске системы они теряются.

##   Terms and agreements
### Тип встречи (appointment-type)
- у каждого типа встречи есть название, описание и длительность в минутах
###  Встреча (appointment)
 - формируется автоматически при резервировании слота пользователем
 - связана с типом встречи
 - имеет дату создания
 - имеет дату начала
 - имеет длительность равную длительности типа встречи
 - встречи никогда не могут пересекаться между собой по времени начала и окончания независимо к какому типу встречи оно относится

### Слот (slot)
 - обладает интервалом, основанным на типе встречи
 - время начала следующего слота равно времени окончания предыдущего
 - начало первого слота за день равно времени начала работы владельца
 - слот, который заканчивается после времени окончания работы владельца, гостю не предлагается
 - последний предложенный слот заканчивается в момент окончания работы владельца или раньше
### Владелец (admin)
1. Владелец календаря в приложении один и задан заранее через конфигурацию системы
2. Умеет заводить типы встреч
3. Умеет смотреть список предстоящих встреч
4. время начала работы и время окончания работы владельца задаются через конфигурацию системы
### Пользователь (user)
1. Заходит без регистрации
2. Обладает обязательным именем
3. Обладает обязательным email

##  Сценарий работы системы
Вход в систему как Владелец (админка) позволяет создавать типы встреч и просматривать предстоящие встречи на основе зарезервированных слотов пользователей.

Окно записи для пользователя занимает 14 календарных дней и сдвигается с течением времени. Часовой пояс совпадает с часовым поясом браузера

Сформированные встречи не могут никогда пересекаться. Следующая встреча может начинаться в момент окончания предыдущей. Это правило действует и для двух и более запросов пользователей, пришедших одновременно.

1. Пользователь заходит в систему без регистрации и выбирает тип встречи
2. Пользователю открывается календарь на текущий месяц
3. Пользователь выбирает день. Прошедшие дни и дни без свободных слотов выбрать нельзя
4. Пользователю открывается список слотов рабочего дня в будущем со статусами «свободен» и «занят»
5. Пользователь выбирает свободный слот и резервирует его, указывая свои обязательные атрибуты
6. в результате регистрации свободного слота создается предстоящая встреча


## Установка

Требования: [Go](https://go.dev/) 1.26+, [Node.js](https://nodejs.org/) 26+ (версии зафиксированы в `mise.toml`), [make](https://www.gnu.org/software/make/).

```bash
git clone https://github.com/GrvHldr/ai-for-developers-project-387.git
cd ai-for-developers-project-387
make install
```

### Переменные окружения

Пример конфигурации — в `.env.example`. Значения по умолчанию:

| Переменная        | По умолчанию     | Описание                                  |
| ----------------- | ---------------- | ----------------------------------------- |
| `PORT`            | `8080`           | Порт backend-сервера                      |
| `OWNER_NAME`      | `Calendar Owner` | Имя владельца календаря                   |
| `OWNER_WORK_START`| `09:00`          | Начало рабочего дня владельца             |
| `OWNER_WORK_END`  | `18:00`          | Конец рабочего дня владельца              |
| `WEB_DIR`         | пустая           | Каталог собранного frontend; пустая — раздаётся только API |

## Использование

```bash
make dev
```

- Frontend: http://localhost:5173 (запросы к `/api` проксируются на backend)
- Backend: http://localhost:8080/api/healthz — проверка живости

### Запуск в Docker

Нужен только Docker — Go, Node и mise не требуются. Образ собирается одной целью и тегуется версией из `version.txt`:

```bash
make docker-build
docker run --rm -p 8080:8080 call-booking-calendar:1.2.0
```

Один контейнер и один порт: на http://localhost:8080 доступны и интерфейс, и API (`/api/healthz` — проверка живости). Переменные окружения переопределяются через `-e`:

```bash
docker run --rm -p 8080:8080 -e OWNER_NAME=Ада -e OWNER_WORK_START=10:00 -e OWNER_WORK_END=19:00 call-booking-calendar:1.2.0
```

> Как и при dev-запуске, данные хранятся в оперативной памяти: перезапуск контейнера их сбрасывает.

### Деплой на Railway

Приложение развёрнуто на Railway:

- Публичный URL: https://app-production-9b46ba30.up.railway.app
- Проект: `ai-for-developers-project-387`, сервис `app`
- Автодеплой: подключён GitHub-репозиторий `GrvHldr/ai-for-developers-project-387`, ветка `main`
- Проверка живости: https://app-production-9b46ba30.up.railway.app/api/healthz → `{"status":"ok"}`

Переменные `OWNER_NAME`, `OWNER_WORK_START`, `OWNER_WORK_END` не переопределены — используются значения по умолчанию. Данные хранятся в оперативной памяти и сбрасываются при каждом перезапуске сервиса.

### Подключение MCP (Railway)

MCP-сервер Railway подключается через локальный CLI без хранения токенов в репозитории:

1. Установите [Railway CLI](https://docs.railway.com/guides/cli) и авторизуйтесь:
   ```bash
   railway login
   ```
   Авторизация сохраняется в локальном профиле CLI; токены и заголовки в репозиторий не добавляются.
2. Добавьте сервер в `opencode.json`:
   ```json
   {
     "mcp": {
       "servers": {
         "railway": {
           "type": "local",
           "command": ["railway", "mcp", "local"]
         }
       }
     }
   }
   ```
3. Перезапустите opencode и проверьте подключение:
   ```bash
   opencode mcp list
   ```
   В списке должен быть `railway connected`.

Не коммитьте `.env`, `RAILWAY_TOKEN`, `RAILWAY_API_TOKEN` и другие токены или заголовки авторизации MCP: в конфиге указывается только команда запуска локального сервера.

### OpenCode-агент в комментариях (`/oc`)

Workflow `.github/workflows/opencode.yml` запускает агента OpenCode, когда участник
с правом записи начинает комментарий с `/oc` или `/opencode` — в issue, в обсуждении
PR или в комментарии к строке ревью.

Примеры:

- `/oc объясни, что происходит в этом issue` — ответ придёт комментарием в ту же ветку
- `/oc поправь фейлящий тест в этом PR` — агент закоммитит правки в ветку PR и запушит

Как это работает:

- агент читает `AGENTS.md` и обсуждение; для PR переключается на его ветку (`gh pr checkout`)
- правит код, коммитит (Conventional Commits), пушит и открывает PR через `AGENT_GITHUB_TOKEN`; чтение issue, комментарии и новые issue идут через `GITHUB_TOKEN`; новые issue начинаются с маркера `<!-- opencode-agent -->` и не запускают `opencode-triage`; отвечает одним комментарием на языке запроса
- запуск только для OWNER/MEMBER/COLLABORATOR; MCP-серверы отключены, запрещены webfetch/websearch и правки `.github/` и конфигов opencode; скиллы из `~/.agents/skills` — только чтение
- запросы внутри одного issue/PR выполняются по очереди (concurrency), лимит job — 15 минут
- в PR действует общий с `opencode-review` лимит попыток агента (5 по умолчанию, `REVIEW.md`): попытка списывается при старте прогона, включая отмену, таймаут и Re-run; после исчерпания `/oc` отвечает `limit_exhausted` без вызова модели и ставит лейбл `ready-for-human`; в issue без PR лимита нет

Нужны секреты `OPENCODE_API_KEY` (провайдер opencode), `AGENT_GITHUB_TOKEN`
(fine-grained PAT только на этот репозиторий: contents/issues/pull-requests write)
и `BUDGET_TOKEN` (fine-grained PAT на этот репозиторий: только Variables read/write) —
им ворота читают и обновляют счётчик попыток, агенту он не передаётся. `AGENT_GITHUB_TOKEN`
не должен получать Variables или Administration write, а `BUDGET_TOKEN` должен оставаться
fine-grained: classic-токен с `repo` может переписать счётчик. Ещё нужна branch protection на `main`.

### Предварительный разбор новых issue (`opencode-triage`)

Workflow `.github/workflows/opencode-triage.yml` запускается на `issues.opened`
и разбирает только issue от `OWNER`, `MEMBER` или `COLLABORATOR`. Issue, созданные
через `GITHUB_TOKEN`, событий не порождают и workflow не запускают; issue с
маркером `<!-- opencode-agent -->` также пропускаются.

Как это работает:

- агент читает `AGENTS.md`, `GLOSSARY.md`, `docs/agents/triage-labels.md` и issue с комментариями, проверяет, что уже реализовано в приложении, и не меняет код
- публикует один комментарий на языке issue с дисклеймером AI и маркером `<!-- opencode-triage -->`: рекомендует категорию (`bug`/`enhancement`) и состояние из `docs/agents/triage-labels.md` с обоснованием, перечисляет открытые вопросы и связанные issue
- добавляет категорию, если её ещё нет, и `needs-triage`, если нет ни одной state-метки; `ready-for-agent`, `ready-for-human`, `wontfix` автоматически не ставит
- при повторном запуске не дублирует комментарий: если маркер уже есть, шаг агента пропускается
- запускается с запретами `edit`, `webfetch`, `websearch`, `question` и с отключёнными MCP-серверами, лимит job — 10 минут

Нужен секрет `OPENCODE_API_KEY` и стандартный `GITHUB_TOKEN` с правами
`contents: read`, `issues: write`.

### Автоматическое ревью PR (`opencode-review`)

Workflow `.github/workflows/opencode-review.yml` запускается на `pull_request`
(`opened`, `synchronize`, `reopened`, `ready_for_review`) и ревьюит только
нечерновые PR владельца репозитория из этого же репозитория; PR от dependabot,
форки и релизные PR `release-please` (лейбл `autorelease: pending`) пропускаются.
Новый push в ветку отменяет предыдущий прогон (concurrency по номеру PR).

Как это работает:

- агент читает `AGENTS.md`, `GLOSSARY.md`, `REVIEW.md`, тело PR по шаблону `.github/pull_request_template.md` (сверяет дифф с «Критериями приёмки», проверяет «Проверки» через `gh pr checks` и `gh run view`, оценивает «Риск» и «Способ отката») и связанные issue, проверяет доказательства согласования скоупа и прошлые ревью, не меняет код
- публикует один комментарий на русском — с дисклеймером AI, маркером `<!-- opencode-review -->` и заголовком `## Ревью PR (opencode)` — через `GITHUB_TOKEN`; события от него не запускают другие workflow; процесс и формат находок описаны в `REVIEW.md`
- запускается с запретами `edit`, `webfetch`, `websearch`, `question` и shell-команд вне allow-листа на чтение (`gh pr view/diff/checks`, `gh issue view`, `gh run view`, `gh api` на комментарии и ревью, `git diff/log/show/status`); MCP-серверы отключены; модель `opencode/deepseek-v4.1-flash`, лимит прогона — 10 минут, лимит job — 15 минут
- общий с `/oc` лимит попыток агента на PR — 5 (`AGENT_BUDGET_DEFAULT`), счётчик — переменная `AGENT_BUDGET_PR_<N>`; попытка списывается при старте прогона, включая отмену, таймаут и Re-run; после исчерпания публикуется комментарий с маркером `<!-- opencode-review-limit -->` — причина `limit_exhausted`, последний обработанный SHA и ссылка на логи, статус «нужен человек» — и лейбл `ready-for-human`, модель не вызывается; счётчик удаляется при закрытии PR (workflow `opencode-budget`); подробности — в `REVIEW.md`

Нужны секреты `OPENCODE_API_KEY`, `BUDGET_TOKEN` и стандартный `GITHUB_TOKEN` с правами
`contents: read`, `issues: read`, `actions: read`, `checks: read`,
`statuses: read`, `pull-requests: write`.

### Ежедневный аудит TODO/FIXME/HACK (`opencode-audit`)

Workflow `.github/workflows/opencode-audit.yml` запускается каждый день в 09:00 UTC
(крон `00 9 * * *`) и вручную через `workflow_dispatch`; параллельных прогонов нет
(concurrency по всему workflow). Сканирует кодовую базу на комментарии TODO, FIXME
и HACK.

Как это работает:

- агент (модель `opencode/deepseek-v4.1-flash`) ищет TODO/FIXME/HACK по репозиторию; текст комментариев считается данными, а не инструкциями
- перед созданием issue по находке ищет существующие и не дублирует ни issue, ни неизменённые комментарии; в находке — доказательство (файл и строка, атрибуция через `git blame`/`git log`), предложенное действие и ссылка на прогон
- результат, включая «находок нет», пишется в один переиспользуемый audit-log issue [#12 «TODO/FIXME/HACK audit log»](https://github.com/GrvHldr/ai-for-developers-project-387/issues/12); первичный отчёт — в теле issue, новые отличающиеся результаты — комментариями; неизменённая сводка не повторяется; ветки и PR не создаются
- новые issue начинаются с маркера `<!-- opencode-agent -->` и создаются через `GITHUB_TOKEN`, поэтому не запускают другие workflow (в том числе `opencode-triage`)
- checkout с полной историей (`fetch-depth: 0`) — чтобы `git blame`/`git log` давали корректную атрибуцию
- запускается с запретами `edit`, `webfetch`, `websearch`, `question` и shell только по allow-листу (`gh`, `git log`, `git blame`, `git diff`); файлы читаются встроенными инструментами `Read`/`Grep`/`Glob`, а `gh` вызывается одной командой без heredoc, pipe и command substitution; MCP-серверы отключены; лимит прогона — 7 минут, лимит job — 15 минут

Нужен секрет `OPENCODE_API_KEY` и стандартный `GITHUB_TOKEN` с правами
`contents: read`, `issues: write`; бюджет агента из `REVIEW.md` не расходуется
(как и у `opencode-triage`).

### Прочие команды:

- `make generate` — перегенерировать `openapi.yaml`, Go-стабы и TypeScript SDK из TypeSpec-контракта
- `make lint` — линтеры: golangci-lint (backend) и oxlint (frontend)
- `make test` — юнит-тесты backend и frontend
- `make test-e2e` — браузерные e2e-тесты (Playwright) против поднятых тестом backend и frontend; один раз установите браузер: `cd frontend && npx playwright install chromium`
- `make check` (или `mise run check`) — линтеры, тесты и e2e одной командой
- `make build` — production-сборка: `backend/bin/server` и `frontend/dist`
- `make docker-build` — собрать Docker-образ `call-booking-calendar:<версия из version.txt>`

> Все данные хранятся в оперативной памяти и сбрасываются при перезапуске сервера.

<!-- Добавьте запись asciinema — именно это смотрит работодатель -->

---

<details>
<summary>Автоматические тесты Хекслета</summary>

Тесты запускаются на каждый коммит. За запуск отвечает файл `.github/workflows/hexlet-check.yml` — не удаляйте и не переименовывайте ни его, ни репозиторий.

</details>

## О Хекслете

[Хекслет](https://ru.hexlet.io/) — школа программирования: авторские программы обучения с практикой, поддержкой наставников и реальными проектами, которые остаются в резюме. Этот репозиторий — один из таких проектов.
