# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

Общие правила для агентов и код-стайл подключаются целиком:

@AGENTS.md
@CODE_STYLE.md

## Хуки Claude Code

В `.claude/settings.json` настроены хуки, которые следят за код-стайлом автоматически:

- после каждой правки `.go`-файла он форматируется (`golangci-lint fmt`);
- перед завершением ответа, если менялись `.go`-файлы, запускается `golangci-lint run ./...`. Если есть ошибки — исправь их, не отключая линтер.

## Что это за проект

Команда ИИ-агентов (Маркетолог, Копирайтер, Монтажёр, Дизайнер), которая ведёт Instagram фитнес-тренера;
тренер общается с агентами в Telegram. Go-сервис + docker compose (`app`, одноразовый `migrate`, `postgres` с pgvector,
`redis`, `s3` на RustFS, `telegram-bot-api` под профилем `telegram`, `media-worker` на образе `media` с ffmpeg). Запуск локально и на хосте — в README.md.

## Команды сверх AGENTS.md

```bash
go test -race -run TestName ./internal/agents/          # один тест
make up && make test-integration                        # интеграционные тесты против compose-postgres (+ одноразовые Redis и RustFS)
make s3-test-up / make s3-test-down                     # одноразовый RustFS для тестов вручную (так же redis-test-up/down)
FFMPEG_TESTS_REQUIRED=1 go test -run TestRunner ./internal/providers/ffmpeg/  # без ffmpeg тесты иначе скипаются
make agent-run AGENT=<name> PROMPT="..."                # прогнать одного агента в compose (нужен ANTHROPIC_API_KEY)
make kb-ingest KB_PATH=./kb/brand KB_KIND=brand         # база знаний в образе (KB_HOST=1 — go run): также kb-search / kb-delete / kb-reembed
make transcribe ARGS="-in video.mp4"                    # нужен ffmpeg и OPENAI_API_KEY
make subtitles ARGS="-in video.mp4 -transcript result.json -out reel.mp4"  # субтитры; нужен ffmpeg с libass
make reel ARGS="transcribe -in edits/x/src.mov -out edits/x"   # инструменты Монтажёра W1 (help — список команд)
make reel ARGS="measure -dir edits/x/v1"                        # measure.json; так же retranscribe, frames [-at T,…]
FFMPEG_TESTS_REQUIRED=1 go test -run TestBurnSubtitlesWithFFmpeg ./internal/subtitles/  # рендер субтитров
INTEGRATION=1 go test -run TestIntegrationPipeline ./internal/mediaworker/  # конвейер Монтажёра на ffmpeg, без Redis/S3
docker compose logs -f media-worker                     # шаги монтажа (step done) с секундами
make edit FILE=/путь/видео.mov [CAPTION=…] [OUT=./edits/x]  # Монтажёр без Telegram; правка: make edit OUT=… REVISION="…"
```

- `make lint`/`make fmt` идут через `scripts/golangci-lint.sh` (запиненная версия), а не через глобальный бинарь.
- Интеграционный тест: в имени есть `Integration`, первой строкой вызывает `pgtest.Connect(t)`. Без `INTEGRATION=1`
  он скипается; с ним получает отдельную свежую БД со всеми миграциями (можно `t.Parallel()`).
  `TestIntegrationPipeline` требует ffmpeg с libass на хосте (`make test-integration` без него падает). Redis — через
  `redistest.Connect(t)` (свой префикс ключей), S3 — через `s3test.Connect(t)` (свой бакет на тест, одноразовый
  RustFS из `make s3-test-up` на `127.0.0.1:9100`, вне compose-проекта).

## Архитектура

### Несколько бинарей — один fx-граф по частям

`internal/` собирает наборы fx-модулей под каждую точку входа:

| Бинарь | Сборка | Что внутри |
|---|---|---|
| `main.go` (сервис) | `internal/app.go: DeclareApplicationOptions` | все провайдеры + health/readiness + agents + gateway + tasks + teamchat + HTTP-сервер (последним) |
| `cmd/agent-run` | `DeclareAgentRunOptions` | postgres + anthropic + embeddings + llmusage + knowledge + kbtool + editplan + ideas.ToolModule + agents, без HTTP |
| `cmd/kb` | `internal/kb.go: DeclareKBOptions` / `RunKB` | postgres + embeddings + knowledge + kbcli |
| `cmd/transcribe` | `internal/transcribe.go` | ffmpeg + whisper + transcription; логи в stderr, JSON в stdout |
| `cmd/roughcut` | `internal/roughcut.go` | ffmpeg + whisper + transcription + roughcut; логи в stderr, файлы в `-out` |
| `cmd/subtitles` | `internal/subtitles.go` | ffmpeg + subtitles (ASS через libass, шрифты `assets/fonts`); логи в stderr; код выхода 2 — подмена шрифта |
| `cmd/reel` (`make reel`) | `internal/reel.go: reelOptions` + `internal/reel_<команда>.go: DeclareReel<Команда>Options` | `reel <команда>`: `transcribe` (`reel_transcribe.go`) — ffmpeg + whisper + transcription + `reel.PrepareModule`; `validate` — без fx; `render` (`reel_render.go`) — ffmpeg + subtitles + `reel.RenderModule` (`config.ParseReelRender`); `measure`/`frames` (`reel_measure.go`, `reel_frames.go`) — ffmpeg + `reel.MeasureModule`/`FramesModule` (конфиг `ParseSubtitlesCommand`), `retranscribe` — как `transcribe` + `reel.RetranscribeModule`; логи в stderr, сводка в stdout; коды выхода: 1 — cut.json невалиден, 2 — командная строка, 3 — сбой |
| `cmd/media-worker` (сервис `media-worker`) | `internal/mediaworker.go: DeclareMediaWorkerOptions` | redis + s3 + media + ffmpeg + whisper + transcription + roughcut + subtitles + editjob + mediaworker; **без** gateway, anthropic, postgres (проверяет `TestMediaWorkerHasNoAppSecrets`); `media-worker healthcheck` — свежесть heartbeat-файла |
| `cmd/edit-local` (`make edit`) | `internal/editlocal.go: DeclareEditLocalOptions` | то же, что `agent-run`, + redis + s3 + media + editjob + editlocal (`editor.Executor` с моделью, «Техничка» — в лог); **без** gateway, tasks, teamchat и HTTP (`TestEditLocalHasNoTelegram`); логи в stderr, сводка в stdout |
| `cmd/migrate` | вне fx (`internal/migrator`) | — |

Долгие CLI-команды (`kb`, `transcribe`, `roughcut`, `subtitles`) выполняются **между** `app.Start` и `app.Stop` или вовсе без `Start`, а не в
start-хуке, чтобы их не ограничивал `APP_START_TIMEOUT`. Новую команду строй так же. `media-worker` — сервис: задания
идут в горутине, запущенной start-хуком; стоп отменяет текущее задание (ffmpeg убивается по контексту). Таймауты старта и остановки
читаются заранее (`config.ParseLifecycle`), потому что это опции верхнего уровня fx.

Каждая сборка парсит только нужный ей конфиг (`config.Parse`, `ParseTranscribe`, `ParseSubtitlesCommand`, `ParseMigrate`, …). Не добавляй
обязательные переменные в общий конфиг, если CLI без них должен работать.

### Агенты — данные, а не код

- `agents/<name>/agent.md`: YAML-frontmatter (`name` = имя папки, `display_name`, `model`, `tools`, `skills`,
  `skill_overrides`) и тело — role prompt. Шаблон: `agents/_example/`. Папки с `_` и `.` не загружаются.
- Скиллы: общие — `skills/<skill>/SKILL.md` (`SKILLS_DIR`), локальные — `agents/<name>/skills/<skill>/SKILL.md`.
  Локальный скилл с именем общего — ошибка старта. В системный промпт попадают только имя и описание скилла,
  тело модель получает встроенным инструментом `load_skill` (его нельзя перечислять в `tools`).
- `internal/agents.Registry` загружает и валидирует всё при старте приложения. Сломанный `agents/` валит старт,
  все ошибки собираются сразу и снабжаются путями к файлам.
- Системный промпт = role + `SafetyRules` (`internal/agents/prompt.go`, единственное место, где они сформулированы) +
  список скиллов.
- `agents.Runtime.Run` — цикл tool use поверх Claude API (`internal/providers/anthropic`): ограничен
  `maxToolIterations`. Ошибка инструмента возвращается модели как `tool_result` с `is_error` и не прерывает прогон.
  При `max_tokens`/`refusal` возвращается частичный `Result` вместе с ошибкой, его `Messages` можно передать в следующий прогон.
- Новый инструмент: реализуй `agents.Tool` и зарегистрируй конструктор в своём модуле с
  `fx.As(new(agents.Tool))` и `fx.ResultTags(agents.ToolsGroup)`. Runtime править не нужно.
  Пример — поиск по базе знаний `search_knowledge_base` (`internal/knowledge/kbtool`, отдельный пакет, чтобы
  `knowledge` и `cmd/kb` не зависели от `agents`). Инструмент, который может быть недоступен (нет ключа), реализует
  `Available() error`: он остаётся зарегистрированным, а реестр предупреждает в логе об агентах, которые его используют.

### Учёт расходов LLM

Каждый вызов API пишется в `llm_usage` (`internal/llmusage`) даже при отменённом контексте, потому что вызов уже
оплачен; ошибка записи только логируется. Цены задаются строкой `LLM_PRICES`
(`model=input/output/cache_write/cache_read`, USD за 1M токенов) и хранятся целыми нано-долларами, без float.
У модели без цены токены считаются, а стоимость — `NULL`.

### Telegram-шлюз и задачи

- `internal/gateway` — четыре бота в одном сервисе: события группы → `gateway.Handler` (быстрый, идемпотентный,
  at-most-once), отправка от имени роли — `gateway.Sender`. Без `TELEGRAM_*_TOKEN` шлюз выключен. Слоты обработчиков
  раздельные: сообщения — `TELEGRAM_WORKERS`, нажатия — свои, события со скачиванием файла — `TELEGRAM_MEDIA_WORKERS`.
- `internal/tasks` — задачи с согласованием: очередь Redis Streams, статусы в Postgres, черновик → `tasks.Notifier`.
- `internal/teamchat` связывает их: `Handler` (события → задачи, кнопки, реплай-правки, команды) подменяет
  `gateway.AckHandler` через `fx.Decorate` **на верхнем уровне** опций (`teamchat.Module` — `fx.Options`, а не
  `fx.Module`: декоратор внутри модуля не дошёл бы до `gateway.Module`); `Notifier` шлёт черновики от бота агента.
  Без токенов `tasks.Notifier` — `tasks.LogNotifier`. Имя агента = роль бота (`agents/marketer`, `agents/copywriter`);
  за Дизайнера пока отвечает `teamchat` фиксированным текстом (`stubTexts`); Монтажёр (`agents/editor`, модель Opus — `model` в `agent.md`, T3.32) — модель решает
  только, что вырезать (`internal/editplan`), а монтирует конвейер в `media-worker` (раздел ниже); на текст в чате он
  отвечает подсказкой прислать видео.
  Из медиа `teamchat` принимает только видео для Монтажёра (`gateway.MediaFilter` разрешает шлюзу скачать только его):
  файл сразу копируется в S3 через `internal/media` (ключ `<MEDIA_KEY_PREFIX>/<chat>/<message>/<file_unique_id>.<ext>`,
  обратно — `media.Store.Download`) и становится задачей Монтажёра. Голосовые и видеокружки принципиально
  не обрабатываются (тренер диктует текст), фото и аудио — пока; на всё это честный ответ без скачивания.
- `tasks.Executor` возвращает `tasks.Output` (текст и, для видео-черновика, ключ видео в S3 — `task_versions.media_key`).
  Агентов маршрутизирует `tasks.RoutingExecutor`: модуль отдаёт `tasks.Route{Agent, Kind, Executor}` в fx-группу
  `tasks.RoutesGroup` (`fx.ResultTags`), декорировать `tasks.Executor` не нужно. Маршрут агента и вида задачи важнее
  маршрута агента; пустой `Kind` — все задачи агента. Сейчас: `editor` → `editor.Executor`, `marketer`/`idea` →
  `ideas.Executor`, остальное — `AgentExecutor`. Маршрут модуля — экспортируемая опция (`editor.Route`, `ideas.Route`)
  внутри его `Module`; `internal.TestTaskRoutes` собирает настоящий `ideas.Module` (и `editor.Route`) и проверяет группу. Тест может подменить
  `tasks.Executor` целиком через `fx.Decorate`.
- Команды тренера — всегда от бота Маркетолога (`gateway.isTeamCommand`, разбор в `teamchat.Handler.handleCommand`):
  `/plan`, `/idea` — задачи; `/status`, `/ideas`, `/idea_done N`, `/idea_drop N`, `/pause`, `/help` (= `/start`),
  `/feedback`, `/onboard` — ответ сразу, без задачи и модели. Новую команду добавляй константой в `gateway/event.go` и
  в `isTeamCommand`, тексты — в `teamchat/texts.go` (на «вы», без технических деталей), строку — в `helpGeneralText`
  и, если она для тренера, в `teamchat.menuCommands` (`TestHelpMentionsEveryMenuCommand`). `unknownCommandText` только
  отсылает к `/help`. Меню (`setMyCommands`) задаёт шлюз при подключении бота: `gateway.Menu` (в модуле шлюза пустое,
  `teamchat.Module` подменяет его `fx.Decorate`, как `Handler`) — у Маркетолога в области группы, у остальных меню
  удаляется (группа, все группы, default); ошибка только в лог.
- Онбординг и пилот (T4.3a, T4.5; `internal/pilot`, миграция 008). `/help` — блок топика (`helpTopicTexts`) + общий
  текст, ≤ 4096 (тест). `/onboard` (`TELEGRAM_ADMIN_USER_IDS`, пусто — все из белого списка): приветствия
  (`teamchat.greetings`: «Планёрка» — Маркетолог, «Исходники» и «Продакшн» — Монтажёр) шлёт бот роли, закрепляет
  всегда Маркетолог (`pinRole`: право на закреп нужно только ему); id, `topic_id` и `pinned` — в `onboarding_messages`,
  повтор редактирует (`gateway.ErrNotModified` — успех) и не закрепляет заново уже закреплённое (закреп — служебное
  сообщение в топике); удалённое (`ErrMessageNotFound`), от другого бота или из другого топика — новое сообщение и
  открепление старого. Тексты: в «Продакшн» приходят только видео-черновики Монтажёра, текстовые черновики — ответом в
  топике запроса (обычно «Планёрка»). `gateway.ErrNoRights` — честный ответ и «Техничка». Автопубликации при старте нет.
  `/feedback` → `pilot.Service.SaveFeedback` (идемпотентно по сообщению; реплай на черновик — `FindByDraftMessage` →
  task_id/версия; пересланный не принимается; > 2000 символов обрезается с пометкой) → копия в «Техничку» через
  `TechReporter` (повторная доставка — снова «Спасибо», без копии). Метрики (`pilot.Compute`, чистая функция) — по
  задачам, **созданным** в периоде (`tasks` + `task_versions` версии 1 + число `task_feedback` kind `revise`): правок
  до одобрения — по запросам правок, не версия − 1 (неудачная правка версию не меняет); карточки `/idea`
  (`marketer`/`idea`) — группа `pilot.IdeasGroup`; есть `Failed`; время до черновика = `created_at` версии 1 − задачи.
  `/status` дописывает блок за 7 дней (ошибка метрик — только лог). `teamchat.WeeklyReport` — горутина по
  `PILOT_REPORT_WEEKDAY`/`PILOT_REPORT_TIME` в `TEAM_TIMEZONE`: неделя (дата в поясе) занимается в `pilot_reports`
  до отправки и освобождается при ошибке; пропущенная досылается в течение `reportCatchUp` (сутки); сводка — одно
  сообщение ≤ 4096 (лишние отзывы — «…и ещё N», тест). Меню шлюз задаёт в фоне (горутина в `pollers`), опрос его не ждёт.
- Бэклог идей (`internal/ideas`, T2.4): `/idea <текст>` → задача `marketer`/`idea` (Input — слова тренера как есть) →
  `ideas.Executor`: модель отвечает финальным инструментом `submit_idea` (сессия в контексте — `ideas.WithSession`,
  как у `editplan`), карточка проверяется (`ValidateCard`) и хранится полями в `idea_cards` по версии, текст черновика
  собирает `ideas.FormatCard` и он же хранится в `idea_cards.content`. Идея делается только из карточки, чей `content`
  совпадает с одобренной версией в `task_versions` (иначе карточку записал устаревший прогон: `ErrCardMismatch`, лог),
  а карточку версии, уже сохранённой в `task_versions`, upsert не перезаписывает (`ErrVersionStored`). Пересланная
  `/idea` помечается в Input (`ideas.ForwardedInput`), промпт говорит, что это чужие слова, а в `ideas` метка не попадает
  в `source_text` — вместо неё флаг `forwarded`; пересланные
  `/idea_done`/`/idea_drop` не выполняются. Правка идеи без карточки прошлой версии (идея до бэклога) —
  `PermanentError` с текстом. Даты для тренера — в `TEAM_TIMEZONE` (`config.Team`, tzdata встроена). `teamchat.Notifier` подписывает «Одобрить» у `idea` как «В бэклог» (`tasks.Draft.Kind`)
  и не пишет «Одобрено.» — номер идеи сообщает `Handler.approveIdea` после `Service.SaveApproved` (вставка из карточки
  одобренной версии, только если задача в `tasks` одобрена; одна идея на `task_id`). Повторное нажатие на уже
  одобренную карточку (конфликт в `tasks`) тоже вызывает `SaveApproved`, а `ListNew`/`ListForPlan` досоздают идеи
  одобренных задач, сохранение которых упало (`SyncApproved`). Статусы: `new` → `planned` → `done`/`dropped`
  (закрыть можно и из `new`); изменения — `UpdaterFn` под `SELECT … FOR UPDATE`.
  **Для `/plan` (T2.2):** возьми `ideas.Service.ListForPlan(ctx, limit)` (новые, старые первыми), передай их модели как
  данные (номер, заголовок, суть, формат, хук; `Idea.SourceText` — слова после `/idea` без метки пересылки,
  `Idea.Forwarded` — идея пришла пересланным чужим сообщением, так и скажи модели), после одобрения плана — `MarkPlanned(ctx, ids)` с номерами идей,
  попавших в план (закрытые и уже запланированные пропускаются).
- Закрывающие теги блоков данных в промптах — `pkg/helpers.ClosingTag`/`EscapeClosingTag` (любой регистр, пробелы
  внутри тега: `< /tag >`); своих регулярок не заводи.
- Порядок остановки fx — обратный порядку регистрации хуков. Хук ожидания фоновой работы регистрируй в конструкторе
  того, кто её запускает (`tasks.provideService`, `teamchat.newHandler`): потребители (шлюз, воркеры) создаются позже
  и останавливаются раньше. Проверка — `teamchat.TestIntegrationStopOrder`.

### Монтажёр: app ↔ media-worker

ffmpeg разбирает недоверенные файлы, а `app` держит токены ботов и ключи API, поэтому монтаж — в отдельном сервисе
`media-worker` (образ `media`, nonroot, read-only root, без портов, только S3/Redis/`OPENAI_API_KEY`).

- **Пока у воркера полные права в Redis и S3** (общий пароль Redis, ключи администратора RustFS): отдельный
  ACL-пользователь Redis и пользователь RustFS только на нужные ключи/префиксы — отдельная задача до деплоя на VPS.
- Видео в «Исходники» → `teamchat` создаёт задачу `editor` / `reels-edit` (`Media` = ключ исходника, `Input` = подпись).
- `internal/editjob` — контракт и «доска» в Redis: stream заданий с consumer group воркеров, `<stream>:job:<id>`,
  `<stream>:result:<id>`, блокировка `<stream>:lock:<id>` с heartbeat, канал `<stream>:done`. ID задания =
  `task-<id>-v<версия>`: повторный запуск задачи находит то же задание. Ключи файлов результата обе стороны
  считают сами (`editjob.Files` от ключа исходника и версии, `MEDIA_RESULT_PREFIX`): рилс, `plan.json` и лог решений —
  свои у каждой версии (`…-v<версия>-reel.mp4`), транскрипт исходника — один. От воркера приходят только числа и код.
- Стадии задания (`editjob.Stage`). Первая версия — одно задание `auto`: транскрипция и план; если решать нечего (нет
  подписи — `Job.Decide`, нет `Plan.Candidates`, чистовой план не длиннее `Job.TargetDuration`) — сразу рендер. Иначе воркер кладёт транскрипт и план в S3 и
  завершает задание статусом `planned`; app спрашивает модель и **заменяет** задание тем же ID на стадию `render`
  (`Board.Replace`: атомарно, только при результате `planned`). Доставка старой стадии воркером пропускается (стадия в
  stream ≠ стадии на доске). `render` читает сохранённый транскрипт (Whisper не вызывается, ключ OpenAI не нужен) и
  строит план с `Job.Settings` (настройки плана, который видела модель, — ID кандидатов те же) и `Job.Edit`.
- Правка («Правки» → реплай, или реплай на видео-черновик) = новая версия задачи: `tasks.ExecuteData.Revision`.
  `editor.Executor` читает транскрипт и `plan.json` версии N−1, модель решает, задание `render` версии N. Накопление:
  `roughcut.Plan.Edit` — все правки до этой версии; новая = прошлая + изменение (`editplan.Apply`). Сквозная проверка
  с Redis, S3 и ffmpeg — `mediaworker.TestIntegrationRevisionWithoutTranscription` и
  `TestIntegrationCaptionDecidedBeforeRender` (`make test-integration`).
- `internal/editplan` (только app): модель (`agents/editor`, правила монтажа — в role prompt, он кэшируется; через
  `agents.Runtime` — расход в `llm_usage`) отвечает **инструментом** `submit_edit` (JSON-схема): вырезать/вернуть слова
  (индексы транскрипта), обрезать начало/конец (секунды исходника для подписи, текущего ролика для правки; слово — по
  середине), принять кандидатов по ID с объяснением, исправить слово
  субтитров — или `cannot` / `unclear`. `Apply` проверяет против транскрипта и плана (индексы, ID, лимиты текста,
  ролик ≥ 1 с, правка что-то меняет) и строит план тем же `roughcut.BuildPlanEdited`, что и воркер; ошибка проверки
  уходит модели, вторая — отказ. Сессия решения едет в контексте прогона (`editplan.WithSession`), поэтому инструмент
  общий; он финальный (`EndsRun`): после принятого решения `agents.Runtime` завершает прогон без лишнего хода.
  Подпись и правка тренера в промпте — блоки данных, которые текст не может закрыть. Воркеру уходит только
  проверенный `roughcut.Edit`: индексы, ID и исправленные слова субтитров (без управляющих и невидимых символов и
  разметки) плюс короткие заметки модели — только в `decisions.log`; текст тренера воркер не видит, в ffmpeg и ASS
  свободный текст не попадает. `editplan.Module` — в app и `agent-run`
  (иначе `agents/editor` не загрузится); в `media-worker` его нет (`TestMediaWorkerHasNoAppSecrets`).
- `internal/editor` (app): `Executor` **не ждёт** воркер — нет результата → `tasks.DeferredError` (задача в очередь,
  попытка не считается, проверка через `EDITOR_POLL_INTERVAL`), `Waker` по каналу `done` будит задачу
  (`tasks.Service.Wake`). Готово → `Output{Text: описание, MediaKey: рилс версии}` (описание новой версии — что
  изменено, `editjob.Summary` в задании); провал → `PermanentError` с текстом по коду или `TemporaryError` (ретраи
  `tasks`), задание забывается, чтобы ретрай отправил новое; нет результата к `Deadline` (`EDITOR_JOB_TIMEOUT`) →
  таймаут. Модель: `cannot`/`unclear`/дважды невалидно → у правки `PermanentError` с текстом (прошлый черновик
  остаётся), у первой версии — автоматическая склейка и пометка в описании; API не принял ключ, `max_tokens`, лимит
  шагов → технический текст + «Техничка»; сеть/429/5xx → `TemporaryError`. Временный сбой рендера после решения →
  та же стадия `render` заново (`Board.Retry`), без Whisper и модели, но не на последней попытке
  (`ExecuteData.LastAttempt`: тогда задание забывается). У задания — отпечаток текста правки (`Job.RevisionHash`):
  задание или результат версии от другой (проваленной) правки забывается, а не отдаётся новой. Воркер пропускает
  доставку и отбрасывает результат, если на доске уже другое задание (стадия или `CreatedAt`) или задания нет вовсе
  (app забыл его: нет воркера, таймаут, провал — запись в stream при этом остаётся). Результат и старт пишутся
  только для задания, которое сейчас на доске (Lua-проверка вместе с записью: `Board.Finish`/`MarkStarted` →
  `editjob.ErrStale`); задание, исчезнувшее с доски во время работы, отменяется на ближайшей проверке доски —
  отдельный тикер `boardCheckInterval` (3 с) в `keepLock`, продление блокировки — по-прежнему раз в TTL/3; ошибка Redis
  не отменяет (T3.19c). Аренда: задание с `Job.Lease` (только `make edit`) текущее, пока ключ `<stream>:lease:<id>`
  хранит этот токен (`Board.Lease`/`RenewLease`/`LeaseHeld`/`ReleaseLease`; токен берётся из задания **на доске**); нет
  ключа или другой токен — `abandonedJob`: доставка не запускается, идущее задание отменяется, и через атомарный
  `Board.Finish` пишется `TemporaryCode` — живой запуск (проспал TTL) сразу повторяет (render — `Retry` без модели),
  у убитого результат истекает. Задания app аренду не используют. `EDITOR_QUEUE_TIMEOUT` + `EDITOR_JOB_TIMEOUT` < 3,5 суток (TTL записей — 7). Проверка —
  `mediaworker.TestIntegrationForgottenJobIsSkipped`. У правок технические тексты свои — без
  «пришлите исходник». Остановку app ничего не держит.
- `internal/mediaworker`: `Worker` берёт задания по одному, под блокировкой; ack — только после записи результата;
  у задания с результатом — ack и повторное уведомление; заблокированное оставляет до повторного claim (через 2 TTL),
  чтобы не потерять задание умершего воркера. `Pipeline`: скачать → probe и лимиты → Whisper (или транскрипт из S3 у
  `render`) → `roughcut.Cut(PlanOnly)` → `subtitles.BurnSubtitles` с `Cut` (склейка, субтитры и экспорт под Instagram —
  один проход ffmpeg) → загрузить рилс, план, лог решений (с решениями модели) и транскрипт исходника.
  Скорость рендера (T3.11): частота черновика ≤ `roughcut.MaxFrameRate` (30; 60 → 30, 59.94 → 29.97, 50 → 25 —
  `targetFrameRate`), по ней же `SnapToFrames`, `trim` по кадрам и субтитры; в графе `fps` стоит до `split`, кадр
  уменьшается до 1080×1920 сразу после склейки, а тонмаппинг HDR (zscale, float32) идёт **после** scale — на 4K он
  самый дорогой фильтр; x264 `veryfast` CRF 20. Замер — `subtitles.TestRenderSpeed` (`RENDER_BENCH=1`, job media-image,
  `--cpus=2`), цвет против старого порядка — `TestBurnSubtitlesWithFFmpegToneMap` (HLG и PQ). Исправленные
  слова субтитров (`Edit.Words`) меняют только субтитры, план строится по исходным словам. Причины отказа —
  `editjob.FailureCode`.
- Режим монтажа (T3.10): `roughcut.Edit.Mode` — `talk` (пусто, как раньше) или `workout`: `BuildPlanEdited` в
  workout не режет паузы, паразиты и дубли, только явное (`Edit.Remove`, `Edit.CutTime` — вырезанное по времени
  исходника, принятые кандидаты); кандидаты ищутся одинаково в обоих режимах (ID стабильны). Режим, `CutTime`,
  подписи упражнений (`Edit.Titles`, время исходника, `End` 0 — до следующей) и `Edit.Mute` накапливаются по версиям,
  как остальная правка. Эвристика в воркере на стадии `auto`: `Plan.SpeechShare` (доля исходника, которую
  оставляет автоматическая разговорная склейка; та же цифра в промпте модели); если она меньше
  `MEDIA_WORKER_MIN_SPEECH_SHARE`, разговорный план не строится (`ErrInvalidPlan`) или слов нет — план строится в режиме workout и задание завершается
  `planned` (модель спрашивается и без подписи, «нет речи» больше не отказ); без модели (технический сбой, перегрузка на
  последней попытке) рендерится этот план целиком с пометкой. Подписи: `roughcut.RemapTitles` переносит их на время
  рилса, `subtitles` рисует стилем `title` из `style.yaml` (у края, противоположного субтитрам; валидация — не
  перекрывать субтитры и зоны Instagram); текст проверяет `editplan` (≤ 40 символов, без управляющих/Cf-символов и
  `{}\<>`), ASS экранирует. `Edit.Hide` (`hide_words`) — слова, скрытые только в субтитрах (`roughcut.SubtitleTranscript`),
  видео и звук не режутся; посторонние фразы распознавания в тренировке убираются так, а не `remove_words`. Описание
  черновика ≤ 920 UTF-16 (`editor.fitDescription`): заголовок и пометки первыми, хвост списков режется с пометкой. `Mute` — `volume=0` в графе (дорожка остаётся), субтитров речи нет. Проверка с ffmpeg —
  `mediaworker.TestIntegrationWorkoutKeepsPauses` и `TestIntegrationNoSpeechIsPlanned`. Черновик длиннее
  `EDITOR_REELS_MAX_DURATION` — пометка в описании.
- Редакторский отбор (T3.16a): `editjob.Job.TargetDuration` (`EDITOR_REELS_TARGET_DURATION`, по умолчанию `60s` с T3.20; `0` —
  отбор выключен, ролик сокращается только по длине из подписи или правки через `target_seconds`; при `60s` — стадия `auto`
  разговорного ролика (не мало речи), чей чистовой план длиннее цели × `roughcut.TargetMargin` (1,1), завершается
  `planned` и без подписи/кандидатов; app решает по той же `roughcut.LongerThanTarget`.
  `editplan.Request.TargetSeconds` → `Selecting()` (первая версия, talk, длиннее цели с запасом; диапазон `TargetRange` —
  половина цели…цель): промпт просит отбор, `Apply` (`buildSized`) требует длину в диапазоне ±15 %; `target_seconds`
  в `submit_edit` — длина, названная тренером (подпись или правка, любой режим), ±15 %. Отбор — только `remove_words`/
  trim, без перестановки и рендера. `Outcome.Selected` (только если ролик стал короче хотя бы на 0,5 с; «не сокращай» — `target_seconds` = текущая
  длина) → `Summary.Selected` (заголовок «сократил под рилс», строки
  «Оставил главное…», «Не вошло…» вместо строки на каждый фрагмент). Без решения (сбой — `fallBack` как у тренировки,
  или `cannot`/`invalid`/нет ответа) рендерится чистовой план с пометкой `longFailedNote`/`longUnchosenNote`. `Edit.Notes` —
  решения (их считает «Решения монтажёра: N»), `Edit.Details` — служебные строки (длина, невошедшие фразы, нерешённые
  повторы, обе фразы которых в ролике). `fix_words.word` — слово по индексу, как его прочитала модель: не то — ошибка
  проверки. Промпт: расшифровка по фразам
  (`editplan.phrases`: интервал или причина выреза, сегмент, пауза > 0,7 с, ≤ 8 слов; начало, длительность, начало в
  ролике) с диапазонами индексов слов.
  Проверка — `mediaworker.TestIntegrationSelectionForLongTalk`.
- `make edit` (T3.18, `internal/editlocal`, `scripts/edit.sh`): синтетическая задача (ID = `editlocal.TaskIDBase`
  10^18 + `INCR edit-local:seq`, исходник — чат `editlocal.LocalChatID` 1, имя `local-<8 hex>`; занятый в S3 ключ не
  перезаписывается — следующий ID), `editor.Executor` в цикле как воркеры задач (`DeferredError` — ожидание ≤ 5 с или
  канал `done`, остальное кроме `PermanentError` — ретраи с бэкоффом `TASKS_*`, `LastAttempt`, прогон ≤ `TASKS_TIMEOUT`;
  отмена контекста — `Board.Forget` задания, воркер его отменяет; аренда — `editlocal.LeaseBoard` кладёт токен прогона
  из контекста в `Job.Lease`, `Runner.holdLease` берёт ключ (TTL `DefaultLeaseTTL` 20 с) и продлевает раз в 5 с и перед каждым
  прогоном исполнителя только Lua «свой или нет ключа» (`RenewLease`): чужой токен — прогон останавливается с
  `editlocal.ErrLeaseTaken` («эту версию монтирует другой запуск»), задание не трогает; после `docker kill` воркер бросает
  задание до 25 с; задание версии с чужим токеном (убитый прогон) `dropStale` снимает с доски перед прогоном, кроме
  `done` с тем же `RevisionHash`), файлы версии из S3 → `OUT/v<N>/`, `OUT/state.json`
  (`format` 1, `pending` — сделанная, но не скачанная версия; без FILE/REVISION — докачка) и `OUT/.lock`.
  Расход модели — `editlocal.UsageMeter` поверх `agents.Runtime` (decider собирается в модуле, не из `editplan.Module`).
  Makefile экспортирует `FILE`/`CAPTION`/`OUT`/`REVISION` через `$(value …)` (без раскрытия `$`); «образ старше кода» —
  общий `scripts/image-age.sh` (и `kb.sh`). Проверка — `mediaworker.TestIntegrationEditLocalRevision`/`…Caption`/`…Hook` (`EDITOR_HOOK_TITLE`).
- Заголовок-хук (T3.15b): `roughcut.Edit.Hook` (накапливается по версиям, `omitempty`), `hook_title` в `submit_edit`
  (текст — поставить/поменять, `""` — убрать, нет поля — оставить; `editplan.checkHook`: 1–14 слов, ≤ 90 символов, без
  управляющих/Cf-символов, `{}\<>`, эмодзи и `#`; обрамляющие кавычки и точка в конце снимаются — `normalizeHook`). `EDITOR_HOOK_TITLE` (по умолчанию `true`) → `editjob.Job.Hook`:
  стадия `auto` всегда завершается `planned`, `editplan.Request.Hook` просит модель предложить хук.
  Без подписи первая версия — чистка (`Request.CleanupOnly()`, ниже), при `EDITOR_CLEANUP=false` —
  `Request.HookOnly()` (talk без подписи, спорных повторов и отбора: промпт «предложи только заголовок-хук», `Apply`
  отклоняет вырезы и обрезку); без модели — `fallBack`, черновик без заголовка. Хук модели — со строчной
  (`editplan.hookOf` → `lowerFirst`: не трогает первое слово с другими заглавными — аббревиатура, CamelCase — и текст,
  который есть в подписи или правке тренера как есть; пункты на экране не трогает). Модель не
  поставила хук (без подписи) — последняя строка описания `editor.noHookHint`. Воркер передаёт
  `Plan.Edit.Hook` в `subtitles.CreateSubtitlesData.Hook`: событие стиля `hook` (Manrope Regular 60, белый, по центру; слой 2,
  `\fad`, ≤ 4 строк с переносом по словам и `\fscx`; ключевое слово `highlight` и плашка `box` — опции, выключены;
  текст без управляющих/Cf, ≤ 90 символов по словам) с 0 до min(длина ролика, clamp(конец первого сегмента + 0,5 с,
  `hook.min_duration` 2,5, `hook.max_duration` 8)); субтитры, начавшиеся до конца хука,
  получают `MarginV` под ним на всё своё время (`Style.hookSubtitlesMargin` по фактическому числу строк хука), а под
  ними — подложка `Shade` (первое событие, слой 0, векторный прямоугольник с `\blur` и прозрачностью виньетки) до
  конца последнего сдвинутого субтитра; граф ffmpeg не меняется. Валидация стиля — хук и сдвинутые субтитры не
  пересекают друг друга, подписи упражнений и зоны Instagram. Строка описания —
  первой в `Outcome.Changes` (`editplan.hookLines`). Проверка — `mediaworker.TestIntegrationHookTitle`,
  `TestIntegrationHookRender` (без Redis/S3, в media-image), `subtitles.TestBurnHookWithFFmpeg`.
- Оформление как у референсов (T3.17). Стиль `subtitles.WordsStyle` (`assets/subtitles/style-words.yaml`, тесты
  этой раскладки и интеграционные тесты воркера, кроме `TestIntegrationTrainerStyle`, берут его явно —
  `mediaworker.wordsStyleFile`) — `layout.mode: word`; фразовый — `PhraseStyle`, `style-phrase.yaml`:
  `subtitles.wordCues` — по слову (число с единицей — одним событием: `joinThousands` склеивает «10 000»,
  `markNumberGroups(…, true)` размечает и группу сразу после группы, новая группа начинается с числа; тире не
  показывается; слово, за которым следующее
  начинается раньше `word_box.min_duration`, — вместе с ним, но не через паузу), строчными, без пунктуации
  предложения; событие держится до следующего (`timeWords`), стиль `Word` — BorderStyle 3 (плашка = outline цвета
  `word_box.box` вокруг глифов, поэтому всегда по слову) с `\an7` у `word_box.x/y`, `\q2`, длинное слово — `\fscx`.
  Виньетки и сдвига под хук в word нет (`shade` → nil, `hookSubtitlesMargin` → 0), хук всегда сверху, подписи
  упражнений — снизу. Hide/fix слов — до субтитров (`roughcut.SubtitleTranscript`), в обеих раскладках.
  Пункты на экране: `roughcut.Edit.ScreenNotes` (`list_title`/`list_item`/`callout`, время исходника, `omitempty`,
  накапливаются; `screen_notes` в `submit_edit` — весь список версии, `[]` убирает, нет поля — оставить;
  `editplan.checkNotesInput`: ≤ 12, ≤ 40 символов, как хук без разметки/эмодзи/`#`; только talk; чистка их
  разрешает; новый элемент на вырезанном слове — отказ модели, если следующий оставленный кусок дальше допуска переноса
  минус `roughcut.NoteCheckSlack` 0,6 с (`roughcut.NoteShown`; раздел ближе `PadBefore` + `NoteCheckSlack` к другому
  элементу в ролике — тоже отказ), прежние просто пропадают) → `roughcut.RemapScreenNotes` (начало в вырезанном куске — на начало следующего
  оставленного, если оно не дальше `noteShiftReach` = `wordInnerReach` + 0,2 = 0,6 с, у раздела — `sectionShiftReach`
  3 с; иначе убрать; в `Service.Cut` заметка на начале слова сначала переезжает на его начало после `trimSilentEdges` —
  `notesOnTrimmed`, T3.22) → `roughcut.Result.ScreenNotes` → `subtitles.CreateSubtitlesData.Notes`.
  `subtitles.noteBlocks`: элемент ждёт конца хука; пункты копятся под заголовком до конца списка (свой `end`, следующий
  не-пункт или 5 с после последнего), ≤ `hookLines` строк — ранние пункты уезжают; выноска — одна на 1,5–3 с; блок —
  событие стиля `Hook` (слой 2), `\fad` только на краях серии. Во фразовой раскладке субтитры под блоком сдвигаются как
  под хуком, подложки хука и блоков — `shadeEvents` (не перекрываются). Описание — `editplan.notesLine` сразу после
  строки хука. Ник и карточка: `REELS_HANDLE`/`_ICON`/`REELS_END_CARD` (`config.Editor`, app) → `editjob.Job.Branding`
  (проверка `editjob.CheckHandle` `^@[a-z0-9._]{1,30}$`, `subtitles` вызывает её же — `fx.Invoke(checkBranding)` при старте app и
  `Pipeline.branding` в воркере: невалидный — лог и черновик без ника) → `subtitles.Branding`: `brandEvents` — стиль
  `Handle` (`\an9`, слой 3) с векторным значком (кольца — внешний и обратный внутренний контур с заливкой: libass
  вырезает заливку из обводки, поэтому не `\bord`) до начала карточки; карточка (`end_card.duration` 2 с от
  `Transcript.Duration`, не больше трети ролика и только если до неё ≥ 2 с — `cardTimes`, слои 4–5): затемнение
  векторным прямоугольником с `\fad`, значок и ник `\an5` по центру; слова, субтитры и пункты обрезаются по её началу
  (`clipWords`, `clipCues`). `handle.y` 0 — авто (`Style.handleY`: 620 в word, 840 во фразовом, 700 при субтитрах в
  середине). Тени: `hook.shadow` (word — 3 px 75 %), `handle.shadow` (ник, значок и карточка). Валидация стиля: плашка, хук/пункты (4 строки), подписи, ник
  (`handle.max_width` справа, выше кнопок Instagram — `rightButtonsTop` 1000) и фразовые субтитры не пересекаются.
  Проверка — `subtitles.TestBurnReferenceStyleWithFFmpeg` (пиксели; в media-image), `mediaworker.TestIntegrationScreenNotes`,
  скорость — `TestRenderSpeed` (референсный стиль против фразового).
- Стиль тренера (T3.20) — `subtitles.DefaultStyle` (`assets/subtitles/style.yaml`). Файл стиля: `base: trainer |
  words | phrase` (`ParseStyle`: сначала читается только `base`, затем строгий разбор `styleDocument` поверх него); без
  `base` — `PhraseStyle`, поэтому старые файлы не меняют вид (`TestStyleFileBase`: `testdata/style-t3.17.yaml` →
  `WordsStyle`); `TestStyleFileIsDefault`, `TestWordsStyleFile`, `TestPhraseStyleFile`. Фразовая раскладка (Manrope
  Regular 60, белый, `margin_top` 455, ≤ 30 символов, без акцентов и виньетки), `layout.lowercase_sentences`
  (`lowerSentenceStarts`: первое слово после `strongBreak` со строчной, слово с ≥ 2 заглавными — как есть). Хук:
  `hook.margin`/`margin_side`/`max_lines` (свои отступы и строки, 0 — как раньше), `hook.until: section` (`hookEnd` —
  до первого `SectionNote`, clamp min..max: 1,8–2,5 с), `hook.hide_subtitles` (`hideUnderHook`: субтитр под хуком
  убирается, начатый под ним — с конца хука, остаток < 0,5 с — нет; сдвига под хук нет), `hook.animation: select`
  (`selection.go`: ширина строки — `hookTextWidth` по таблице ширин заглавных Fira `firaAdvances`, иначе
  `char_width`; `selectLines` — меньше строк при масштабе ≥ 93 %, предлог в конце строки допустим, если иначе хук
  мельче; масштаб всего хука `\fscx\fscy` ≥ 60 %; текст и рамка `\p1` (кольцо + 4 маркера, отступ 16 px) — общий
  `\move` и `\t(…,0.5,…)` (замедление); стоят маленькими (35 %, на 30 px ниже, правый край — как у хука на месте, но
  не левее 990 px: растёт влево, прижавшись правым краем) 0,95 с, растут 0,28 с, рамка до +0,18 с; курсор `\an7`
  догоняет угол рамки `cursorSteps` прямыми `\move` (центр линейный, масштаб — по степени 0,5), уходит в 1,67 с). Разделы: `roughcut.SectionNote` (`section` в `screen_notes`, ≤ 24 символов, `editplan.notesLine` — «N
  раздела») → `subtitles.splitSections` (только при `section.enabled`; иначе — выноски) → `sectionBlocks` (ждёт хук;
  держится до конца первого сегмента после фразы-заголовка — `readsHeading`: начало ±0,3 с от раздела и конец раньше
  `min_duration`; 2,5–6 с; следующий заменяет) → стиль `Section` (`\an8` на `section.margin`, высота строки = кегль);
  `hideReadings` (`readings.go`, только нарисованные после `separateBlocks` разделы) убирает из субтитров только слова,
  которыми тренер читает заголовок (начало ±0,3 с от раздела; слова заголовка в любом порядке, числа словами и
  порядковые — как цифры, до 2 «номер/пункт»; совпало ≥ ½ заголовка и ≥ ½ прочитанного), остаток фразы показывается; `separateBlocks`: выноска/пункт, начатые при разделе, заменяют его,
  идущие при его начале — заканчиваются. Верхняя строка: `REELS_TOPBAR_LEFT`/`_RIGHT` (`config.Editor`)
  → `editjob.Branding.TopbarLeft/Right` (`editjob.CheckTopbar`: ≤ 40 печатных без `{}\<>`; `Branding.Validate` —
  ник необязателен, если есть строка) → `subtitles.topbarEvents` (`\an4`/`\an6` у `topbar.side` на `topbar.y`,
  правый — `\fs right_size`, слой 3, до карточки). `handle.enabled` (в стиле тренера false: ни ника, ни карточки —
  `cardTimes`; `editor.WarnHiddenHandle` при старте app предупреждает, если `REELS_HANDLE` задан, а
  `SUBTITLES_STYLE_FILE` (читается в `config.Editor`) пуст или файл тренера). Мат: `subtitles.censor` (корни с префиксами/целые слова, маска — вторая буква корня) в
  `tokensFromTranscript`, `cleanWords` (хук, пункты, разделы) и `titleEvents`; исключения `obsceneExceptions`
  («Ебола», «ебонит»); звук не трогается. Валидация: верхняя строка, хук,
  разделы, субтитры (и под хуком), подписи — врозь. Проверка — `subtitles.TestBurnTrainerStyleWithFFmpeg` (пиксели
  против замеров рилс тренера ± 12 px; в media-image), `mediaworker.TestIntegrationTrainerStyle` (умолчания
  `config.Editor`: отбор под 60 с, хук и 3 раздела, правка «убери разделы»).
- Фразы субтитров тренера (T3.23, только при `layout.phrases.enabled` — в стиле тренера; `PhraseStyle`/`WordsStyle`
  не меняются, `TestSyntheticTalkOldPieces`). `subtitles.speechCues`: токены → `fixOrthography` (`orthography.go`,
  `layout.orthography`: дефисы `hyphenHosts`+то/нибудь/либо — не «то,», не после «потому/так/оттого что», не «, чем/как
  то» (`conjunctionThen`), `hyphenPairs`, `hyphenBeforeBreak` «по-моему,», `compoundPrefixes` онлайн-/фитнес- по
  основам существительных («тренировк», не «тренир…»); «ё» — `yoWords`, «всё» по соседям; слово-связка с заглавной
  посреди предложения → `strongBreak` перед ним, строчную даёт `lowerSentenceStarts`) → `hideReadings` →
  `phraseGroups` (`phrases.go`: граница — `strongBreak` или пауза ≥ `gap`, но не после проклитики при паузе ≤
  `hold_gap`; длинная — `bestCut`: куски ≥ `split_words`, оба влезают, `cutSense` предложение > запятая > союз >
  прочее > `brokenCut` (после проклитики/перед энклитикой), баланс; короткий кусок — `glueSide` к соседу в своём
  предложении, иначе следующему, через паузу ≤ `hold_gap`, не через `glueBarriers` (конец хука, начало раздела и
  `noteBlock.at`); не влез — `rebalance`/`evenCut` двигает разрез) → `cueLines`/`phraseLines` (штраф строке,
  кончающейся проклитикой, или следующей с энклитики; бонус — пунктуация) → `hideHookRepeat` (`hook.hide_repeat`:
  начало ≤ конец хука + 1 с, совпало ≥ ⅔ содержательных слов хука и ≥ ½ своих — `contentWords` без служебных и
  стоп-слов, окончания — `sameWord`) → `timeCuesWith(phraseTiming)` (≥ `min_duration`, держится до следующего через
  `hold_gap`) → `hideUnderHook` → `leadUnderSections` (`section.lead` 0,2 с с T3.27, было 0,35: субтитр, чья речь начинается с
  раздела, — вовремя, но не раньше раздела + lead, никогда не выкидывается; заходящий в раздел — до его начала; речь
  не задерживается: тишина под разделом — только пауза в звуке). `sectionShown` — до конца первой фразы раздела,
  ≥ `min_duration`. `renderASS`: `\fad(layout.fade_in,0)` только после зазора (`fadeIns`). Хук: `hook.fit_scale` 75 —
  `selectLines` берёт меньше строк с уменьшением, а не третью строку. `hideReadings` (запасной путь для планов, где
  чтение не вырезано): `noteBlock.at` (раздел ждал хук — чтение ищется и там), после `strongBreak` чтение продолжают
  только «номер/пункт» или число, ведущее «и/а/итак/ну/так» прячется вместе. Проверка — `TestSyntheticTalkPhrases`
  (≈1 мин: с T3.27 склеек через границу предложения 0, короткие — только целые предложения, ровно 5; остальные ≥ 1,5 с, ≤ 2 строк по 30), `TestTrainerSectionLead`, `TestBurnTrainerStyleWithFFmpeg` (её хук
  ± 12 px; хук длиннее — две строки, низ ≤ 640; «чтение сказано» — раздел один, «чтение вырезано» — раздел и вопрос).
- Предложения и орфография субтитров тренера (T3.27). Граница предложения — `sentenceEnds` (`strongBreak` без
  `token.open`; `markOpenEnds`: `open` — конец сегмента Whisper без знака, если следующий сегмент начинается со
  строчной — предложение продолжается; с заглавной — новое предложение). `glueSide` клеит короткий кусок только внутри
  предложения; короткое предложение целиком (`wholeSentence`), видное меньше `layout.phrases.min_duration_short` (0,6 с;
  у тренера отдельные «второе» 0,5–0,7 с; `shownFor` — до следующего через `hold_gap`), — к следующему предложению
  целиком, порядковое (`isOrdinalSentence`: ≤ 2 слов, `isEnumerator` по `readingNumbers`, точка) — и к первому куску
  длинного; `introduction`: «второе.» → «второе:», следующее слово со строчной (одна заглавная). Иначе стоит отдельно;
  назад через границу — никогда, `rebalance` — только внутри предложения. `commaChains` (в `speechCues` при
  `phrases.enabled`): ≥ 2 подряд односложных предложений с точкой (не порядковые) в пределах `hold_gap` — через
  запятые. Орфография: `respell` («оффлайн» → «офлайн»), `yoStems` («тренажёр», «четвёрт» + ы/а/о/у — не «четверть»),
  `replaceWord` сохраняет капс; `joinHyphen` для `compoundPrefixes` — через паузу ≤ `compoundMaxGap` 1 с и через
  `open`-конец (вероятная причина «онлайн тренировка» в вопросе под СТРАХ 1 — медленный вопрос: пауза ≥ 0,3 с или
  конец сегмента между словами; пословных таймингов в данных нет; обхода `fixOrthography` нет — речь идёт только через
  `speechCues`). `questionMarks`/`asksQuestion`: ведущие «ну/и» пропускаются, «так» — только перед вопросительным словом;
  «а что если», «что если», «а вдруг» (не + `conditionalAside`) — как и остальные, при запятой только с вопросом в
  последней части (`clauseAsks`, не «кто знает»); «а если», `questionWords` (после «а» тоже; «разве что» — нет,
  «сколько» — только с `howMuch` или «раз в»), «X ли» (не `liStops`: вряд/навряд/едва/то/чуть/не) — без запятой
  или если после последней запятой вопросительное слово (`clauseQuestions`), без «потому/ни»; «сколько раз в» — только с `periods`. `sectionQuestions`
  (после `hideReadings`): первое предложение раздела с «а если / а что если / что если» — «?» и с запятой, кроме
  ответа в последней части (`answers`: «то», «ничего», «не страшно», «всё равно», повелительное на -йте/-ите/-ьте). Тексты модели
  (хук, пункты, разделы, подписи упражнений `titleEvents`) — `textOrthography` при `layout.orthography` (без «?»).
  Синхрон: `BurnSubtitles` передаёт стыки `cutJoints(data.Cut)` (`CreateSubtitlesData.joints`); `leadUnderSections`
  считает `section.lead` 0,2 с от стыка, если раздел стоит ≤ `jointWindow` 0,3 с после него, иначе от раздела; не
  раньше раздела. Хук: `selectLines` сравнивает варианты по `fitScaleOf` (без зажатия); при `hook.fit_scale` — две
  строки до `trainerTwoLineScale` 50 % (`hookMinScale`), третья — только если не влезает и так. Проверка —
  `TestSyntheticTalkPhrases`, `TestPhraseGroups`, `TestFixOrthography` (строки «stays»/«gets ?»),
  `TestCompoundAcrossSegments`, `TestTextOrthography`, `TestSectionQuestion`, `TestLeadFromJoint`,
  `TestTrainerHookTwoLines` (≈75 символов — 2 строки), `TestBurnTrainerStyleWithFFmpeg` («a hook of two clauses», «a
  hook of about 75 characters»: низ ≤ 640), `TestTrainerSectionLead`.
- Субтитры тренера, доводка (T3.31). Синхрон вопроса: `leadUnderSections` при стыке ≤ `jointWindow` до раздела
  показывает с `max(стык + lead, раздел)` и первый субтитр раздела, чьё первое слово Whisper начал позже (до стык +
  `lateWordReach` 0,5 с; позже — речь после чтения заголовка, не трогается) — голос начинается у стыка (`cutGrid.around`:
  0,04–0,12 с; вдох у стыка может дать опережение до ~0,15 с), поэтому вопрос ≤ 0,3 с после голоса (в проверке №5
  СТРАХ 2 — 0,35 с: слово Whisper ≈ стык + 0,35); не подтягивается, если между стыком и ним сказано слово (скрытое
  `hideReadings` чтение заголовка: `sectionJoints.said` — токены до `hideReadings`).
  Заглавная: `sentencesAtJoints` (перед `lowerSentenceStarts`, только `lowercase_sentences`): слово с одной заглавной в
  начале куска склейки сразу после слова другого куска без знака (`jointBetween` по серединам слов) начинает
  предложение — Whisper не поставил точку, а между ними вырезаны слова. Стыки — только с вырезанными словами:
  `roughcut.WordCutJoints(plan)` (стык k, если между `Keep[k-1].End` и `Keep[k].Start` есть `Cut` с причиной не
  `pause`) → `CreateSubtitlesData.SentenceJoints` (заполняет `mediaworker` в `render`); у сжатой паузы заглавная остаётся
  (скорее имя); не после проклитики («в | Москве»), не после запятой, не слово с латиницей (Instagram).
  «и я»: `markLeaningSubjects`
  (при `phrases.enabled`) — подлежащее я/ты/мы/вы/он/она/оно/они после и/а/но без знаков (`token.leans`) держится за
  следующее слово как проклитика: `holdsNext` в `sticks`, `splitsAt` (пауза ≤ `hold_gap`), `cutSense` (`brokenCut`),
  `linesScore` (штраф). Вводные (`asides.go`, `asideCommas` в конце `fixOrthography`): запятая перед «если честно»/«честно
  говоря» в конце предложения или перед уже стоящей после них запятой (не после проклитики; «кстати» — никогда), после
  «кстати»/«честно говоря» в начале предложения; «короче» и середина без запятой — нет. Строки: `linesScore` не даёт бонус запятой строке из одного
  слова (`oneWord`). Проверка — `TestLeadLateWordAtJoint`, `TestSentencesAtJoints`, `TestTrainerCapitalAfterJoint`, `roughcut.TestWordCutJoints`,
  `TestMarkLeaningSubjects`, `TestTrainerNotOnSubject`, `TestAsideCommas`, `TestPhraseLinesNotOneWord`,
  `TestSyntheticTalkPhrases` (строка не кончается на `holdsNext`).
- Чистка первой версии и невыполнимые просьбы (T3.19a). `EDITOR_CLEANUP` (по умолчанию `true`) →
  `job.Decide = подпись || cleanup` (каждая первая версия ждёт модель) и `editplan.Request.Cleanup`.
  `Request.Cleaning()` — первая версия talk без отбора (с подписью и без): поле `cleanup_words` (вырезается как
  `remove_words`, вне чистки и в workout — ошибка проверки) и одна строка описания `cleanupLine`
  (`editplan.CleanupLinePrefix`: фрагменты — подряд идущие слова чистки, бывшие в ролике без неё; секунды — длина без
  чистки − с ней). `Request.CleanupOnly()` — `Cleaning()` без подписи: промпт «почисти ролик» (`cleanupTask`), чистка —
  ещё и `remove_words` с trim (их строк нет), `checkCleanup` запрещает `target_seconds`, `cut_seconds`, подписи
  упражнений, mute; workout можно, но без вырезов; `cleanupFloor`: ≥ 25 % плана без чистки (с принятыми повторами) и
  ≥ 15 с (у ролика < 30 с — половина). Дважды не прошло проверку — автоматическая склейка, `editor.cleanupInvalidNote`
  и хук, если он прошёл свою проверку (`Session` → `Outcome.Edit.Hook`, `editor.renderedEdit`). Отбор (`Selecting`)
  — не чистка, но в задаче «сначала выкинь неудачные дубли… через cleanup_words» (`selectionCleaning`):
  `Request.CleansTakes()` = `Cleaning() || Selecting()` разрешает `cleanup_words` и при отборе (и при
  `EDITOR_CLEANUP=false`) — они в длине отбора и в строке чистки, `cleanupFloor` не применяется; в правках и workout — нет. Подсказки `editplan.writeRepeats`
  (первая версия talk): похожие оставленные фразы в пределах 90 с — общие содержательные слова (без стоп-слов;
  `formsOfWord`: та же основа `stem` — без 1–2 последних букв — или общее начало ≥ 4 букв) ≥ 2 и ≥ 60 % короткой или
  те же слова; разные числительные в обеих фразах — не пара; ряд из ≥ 3 соседних похожих, но разных фраз —
  перечисление, не дубль (одинаковые соседние — повтор, `samePhrase`); лучшие 12 по сходству; повтор подряд — группа
  ≤ 3 слов внутри фразы или соседняя фраза с теми же словами (`inRowRepeats`); слова про съёмку (точные
  формы) и отсчёт «раз два три»/«1 2 3». Описание: «неудачные дубли» в заголовке — при `Result.Retakes > 0`, строке
  чистки или вырезанном спорном повторе (`editjob.Summary.Cleaned` ← `Outcome.Cleaned` или `Outcome.Cut`), пометки длинного
  ролика — по `Plan.Takes` (`cutKinds`); голова описания тоже режется по лимиту (`fitHead`). `declined` в
  `submit_edit` (`editplan.DeclinedKind`: music, color, effects, broll, speed, beauty, reorder) → `Outcome.Declined`
  — заготовленные тексты (`declinedTexts`, порядок `declinedOrder`), только при подписи/правке; с `cannot`, `unclear`
  и edit; правка, которая кроме них ничего не меняет (`errNothingChanged`), — `CannotOutcome`. `editor`: у edit —
  `Summary.Note`, у первой версии `cannot` — `captionDeclinedNote` + тексты, `unclear` — пометка + тексты, у правки
  `cannot` — тексты вместо `cannotRevisionText`, `unclear` — `unclearRevisionText` + тексты. Ошибка длины
  (`buildSized`) называет, сколько секунд вырезать или вернуть и фразы подходящей длины (секунды — пересечение с
  `Keep`, `lengthHint`). Проверка — `mediaworker.TestIntegrationCleanupFirstVersion`, `TestIntegrationCaptionDeclined`.
- Звук и зумы (T3.15a): `ffmpeg.Runner.ExtractAudioMeasured` меряет громкость исходника (`ebur128`) в том же проходе,
  что извлекает звук для Whisper, → `transcription.Result.Loudness` (хранится в транскрипте исходника, render и правки
  не меряют заново). `mediaworker.soundSettings.cut` (`MEDIA_WORKER_LOUDNESS`/`_DENOISE`/`_ZOOM`) добавляет к
  `roughcut.Result.Render`: `RenderOptions.Denoise` (только talk; `apad` → `highpass` → `afftdn` с порогом
  `ffmpeg.NoiseFloorFor` = громкость − 36 dB → `atrim`: задержка `afftdn` 25 мс компенсируется) и `Loudness`
  (`ffmpeg.LoudnessTarget`: −14 LUFS; с измерением — `volume` на цель − измерение и `alimiter` −2 dBTP с `latency=1`;
  без него — `loudnorm` в один проход; исходник тише −50 LUFS и `Mute` — без выравнивания) — цепочка после `concat`
  (`soundChain`); `ffmpeg.Cut.Zoom` (только talk) — jump-cut zoom на кадре 1080×1920 после fit/тонмаппинга, до тени и
  ass: `split` → `crop`+`scale` → `overlay` с `enable` по отрезкам рилса (`zoomGraph`, кусок < 1,2 с не меняет кадр; правило стыков — T3.25).
  Строки «Звук и кадр» дописываются в `decisions.log` после рендера. Проверка с ffmpeg — `TestRunnerLoudness`,
  `TestRunnerSoundSync` (вспышка и щелчок через склейки), `TestRunnerZoom` (кадры на стыках); скорость —
  `TestRenderSpeed` (talk с T3.15 и без на одном раннере).
- Картинка как у тренера (T3.25). `ffmpeg.Cut.Grade` (`grade.go`; только talk, `MEDIA_WORKER_GRADE`/`_EXPOSURE`/`_TOP`) —
  после fit/тонмаппинга и зума, до `Shade` и ass: `format=yuv420p,lutyuv` — кривая экспозиции средних тонов
  `16+219·pow((clip(Y′)−16)/219, 1−EV)` (серый ½ темнеет на EV, чёрный и белый на месте; по кодовым значениям, не в
  линейном свете) и тепло (Cb − `Warmth`, Cr + `Warmth`; красит и чёрные поля `pad` — ≈RGB 5,0,0, не видно), тень
  верха — кадр `shadeSource` (полная до ¼ высоты, косинус до ½) через `overlay`, без `geq` на видео.
  `mediaworker.gradeSettings.forSource`: яркость исходника (`Runner.MeanLuma`: ключевой кадр `-copyts -noaccurate_seek
  -skip_frame nokey` в 6 равномерных точках исходника — `sampleMoments(SourceDuration)`, одинаково у правок; 64×112, HDR
  — с тонмаппингом; кадр, который не декодировался, пропускается; моменты внутри одного GOP дают один кадр) → степень
  кривой, которая приводит среднюю к 110, не сильнее EV (с T3.28 — по оценке рилса, см. ниже); тень верха сходит на нет от `brightSource` 110 к `darkSource`
  100; ошибка замера — лог и пресет как задан, отмена — ошибка задания. Зум: `Zoom.Every` (2 — масштаб меняется на
  каждом втором считаемом стыке; 0/1 — на каждом, как в T3.15) и `Zoom.Must` (время разделов в рилсе —
  `sectionStarts(roughcut.Result.ScreenNotes)`: первый стык длинного куска в [−0,3; +4] с — всегда **приближение**
  1,0 → 1,3, `zoomPlan.closeIn`: уже приближенный кадр возвращается к обычному на последнем стыке до раздела или с
  начала приближения; приближение раздела на соседнем куске без стыка между ними не снимается; счёт `Every` заново);
  `Cut.ZoomChanges` → строка «масштаб меняется на N из M стыков». Строки «Цвет кадра» и «Зумы на склейках» — в «Звук и
  кадр». Проверка — `TestRunnerGrade` (серый Y′ ≈130 → 95–105, верхняя треть темнее нижней > 15, R/B > 1,05, белый
  ≥ 225), `TestRunnerGradeHDR`, `TestRunnerZoom`, `TestZoomedSegments`, `mediaworker.TestIntegrationGradeDefaults`
  (умолчания `config.MediaWorker` через замер и `forSource`), `TestIntegrationTrainerStyle` (разделы → `Zoom.Must`,
  кадры сравниваются при одинаковом зуме), бенч `TestRenderSpeedGrade` (`RENDER_BENCH=1`, 4K30 SDR, до/после T3.25,
  job media-image).
- Свет по кадру (T3.28). `Runner.MeanLuma` → `ffmpeg.Luma` (средняя и верхняя/нижняя трети — 37 строк кадра 64×112,
  в том же проходе); `Grade.Graded` — оценка третей после grade (кривая на средней трети, тень — средняя доля её alpha
  в трети: `shadeShare` 0,98 / 0,15 / 0, наложение чёрного `16 + (Y′−16)(1−α)`; с рендером сходится в ±1 на сером, до ±3 на
  синтетике без цветовых тегов; куски с зумом — своя оценка и своя тень, T3.30; T3.25 на
  исходнике проверки №3 даёт 106,5 / 79 — замерено 106,7 / 78,5). `forSource(sourceLight)`: тень `topFor` —
  `MEDIA_WORKER_GRADE_TOP` как минимум (0 — без тени), больше, если без неё верх рилса не темнее низа на `topGap` 13, до
  `maxFittedTop` 0,7, с долей `shadowShare` по яркости; и не больше, чем держит пол средней `reelFloor` 96 (средняя линейна
  по Top; заданная тень тоже) — тогда в строке «тень на пределе по средней, верх темнее/светлее низа на N». Исходник шире
  9:16 при fit=pad (`framedThirds`, `MediaInfo.DisplayAspect` с поворотом `Rotation` из display matrix/rotate) — тень
  как задана, без подбора;
  кривая — самая слабая (шаг 0,01 EV, не сильнее заданной), при которой оценка средней рилса с этой тенью ≤ `reelLevel`
  99 (низ не темнее, чем в T3.25; серый 130 — по-прежнему −0,30 EV и 30 %). Геометрия тени та же (¼ полная, косинус до
  ½): верхняя треть и так почти вся в полной тени. Тепло ±2 (`gradeWarmth`; ±3 — теплее эталона). Строка «Цвет кадра» —
  трети исходника и ожидаемые средняя и верх/низ рилса. Проверка — `TestGradeGraded`, `TestGradeForSource`,
  `TestGradeForSourceCriterion` (в т.ч. 115/140/90, 120/150/90, 108/135/85, 220/60 — средняя ≥ 95), `TestGradeNote`,
  `TestFramedThirds`, `TestRunnerProbeRotation`, `TestRunnerGradeThirds` (Y′ 150/160/80 → верх ≤ низ − 10; 140/115/90 —
  тень у пола; 95–105, белый ≥ 225, оценка ±4), `TestIntegrationGradeDefaults` (серый и светлый верх над тёмным низом).
- Свет с зумом и чистые стыки (T3.30). `MeanLuma(…, zoom)` в том же проходе меряет и окно зума (`lumaZoomRect`: середина
  1/1,3 по ширине, неподвижная точка 0,4 высоты — как `zoomWindow`; `planeLuma` — трети любого окна кадра 64×112) →
  `Luma.Zoomed`. `Cut.ZoomShare` — доля времени рилса с зумом. `Grade.ZoomTop` (nil — как `Top`): `gradeGraph(…, zoomEnable)`
  кладёт две тени с `enable` — `not(зум)` и зум (каждый кадр — одно наложение, скорость та же); `Grade.Reel` — оценка
  рилса: `Graded` кадра без зума и окна под `ZoomTop`, по доле времени. `forSource(light, share)` → `fitTops`: тень кадра
  как в T3.28, тень кусков с зумом — `topFor` окна до `topGap`, пол средней — `zoomedFloor` (средняя рилса ≥ `reelFloor`
  при тени кадра, кусок с зумом не темнее куска без зума больше чем на `maxZoomedDrop` 6 — свет на стыке не скачет;
  упор — хвост «тень на кусках с зумом на пределе…» в строке); кривая — по оценке рилса; окно не считается без третей кадра
  (`sourceLight.zoomed`). «Цвет кадра» — оценка рилса и «зум на N% рилса: без зума верх/низ …, с зумом …, тень на кусках
  с зумом N%». Стыки: `speechLevels.removedBorder` — где кончается звук вырезанных слов со стороны оставленного (край
  Whisper, если рядом тихо; иначе — тихий отрезок > `speechHole`, иначе ближайший к вырезанному тихий ≥ `minBorderQuiet` 2
  окон (дальний может быть смычкой в окончании оставленного), иначе середина самого тихого окна; не дальше края
  оставленного слова); `around`, `lead` (первый кусок после вырезанного) и `finish` (хвост перед
  вырезанным в конце) берут его вместо краёв Whisper (проверки №4/5: вырезанное слово звучало на 0,1 с раньше — обрывок
  в хвосте куска; на 20 мс позже — щелчок в начале следующего). Проверка — `TestRunnerGradeZoomThirds` (половина рилса с
  зумом: верх ≤ низ − 10 по рилсу и по кускам; кадры по обе стороны стыка — каждый со своей тенью), бенч
  `TestRenderSpeedGrade` (с `ZoomTop` и замером окна), `TestGradeReel`, `TestCutZoomShare`, `TestPlaneLuma`,
  `mediaworker.TestGradeForSourceZoom`, `roughcut.TestRemovedBorder`, `TestCutGridAroundRemovedSound`,
  `TestReelEdgesAroundRemovedSound`.
- Склейка, громкость, скорость правок (T3.19b). Точки разреза — по уровню звука (`ffmpeg.Runner.AudioLevels`: моно
  16 кГц PCM во временный файл, RMS по 10 мс; `roughcut/levels.go`: `newSpeechLevels` — порог речи 40 % от шумового
  пола (p10) к громкой речи (p95), не ниже пола + 10 dB, без контраста 15 dB — `nil` и поля вокруг слов 0,12/0,18;
  уровни не читаются при `CutData.Plan` и в workout): `Service.Cut` → `buildPlan(…, cutGrid)` (у `BuildPlanEdited`,
  которым пользуется app, сетки нет — его план проверочный, точки ставит воркер; `SpeechShare` всегда по полям).
  Пауза, слышимая длиннее `MaxPause` (0,3 с), сжимается до `breathPause` 0,15 с ± полкадра (`cutGrid.pause`: хвост —
  самая тихая точка `tailMin`…`tailMax` 0,06–0,10 с после звука, из равных — поздняя; вступление ≥ `leadMin` 0,04 с),
  вокруг вырезанных слов — `cutGrid.around` (добирает вдох: сначала раньше `next`, не раньше конца вырезанного, потом
  позже `end`, не дальше его начала), края ролика — `lead`/`tail`. `Plan.SoundLevels` (p10/p95/порог), `SoundCuts`,
  `LongPauses` (паузы > 0,3 с) — строки в `decisions.log`. Громкость: `Runner.fitLoudness` перед рендером
  (`BurnSubtitles`/`RenderSegments`, только с измерением исходника) гоняет звук склейки без картинки (`soundGraph`,
  один вход) с той же цепочкой и `ebur128`, поправляет `LoudnessTarget.Correction` (≤ 3 прохода, допуск 0,1 LU, после
  первого — секущая с наклоном ≥ 0,25, ±12 dB); ошибка замера (не отмена) — рендер без поправки, `SoundReport.FitError`
  → лог воркера. Лимитер — на 192 кГц (`aresample` вокруг `alimiter`, предел −2 dBTP → после AAC ≤ −1,0 dBTP).
  Звук черновика — AAC 192k (на 128k кодек поднимал true peak ярких звуков на 4+ dB); готовый файл меряется отдельным
  проходом (`measureFile`), true peak выше −1,0 dBTP — звук пересобирается из исходника той же склейкой с потолком
  лимитера ниже на превышение + 0,5 dB и усилением, подобранным заново `fitLoudness` (`capFilePeak`, `cutSoundGraph`, видео копируется,
  `+faststart`, ≤ 3 dB, `SoundReport.PeakCut`; громкость не падает под −14,5); его ошибка (не отмена) задание не роняет —
  файл как есть, `SoundReport.PeakError`; поправка, упёршаяся в ±12 dB, — `SoundReport.CorrectionCapped` → `BurnReport.Sound.Output` → `subtitles.BurnResult.Sound`
  → строка «Громкость» с итогом и true peak. Скорость: `ffmpeg.groupSegments` (inputs.go) — куски с промежутком < 3 с в
  группу, группа — свой вход с `-ss` (за 0,5 с, целыми кадрами) и `-t`, `-threads 2`; число входов —
  `inputLimit(RenderOptions.Source)` по бюджету памяти декодеров `decodeMemoryBudget` (~1,3 ГиБ / (w·h·байт·1,5·16),
  2…8: 4K 8 бит — 7, 4K 10 бит — 4; `MediaInfo.Frame()` из width/height/pix_fmt), слияние по кратчайшим промежуткам;
  группа, чья перемотка в первых 2 с, — без перемотки; внутри группы граф прежний (`writeGroup`, время кусков минус
  `base`, сдвиг `shift`). Проверка — `TestRunnerRenderSeeksGroups` (кадр в кадр через перемотки),
  `TestRunnerJointsWithoutClicks`, `TestRunnerLoudness` (−14 ± 0,5), `TestRunnerTruePeakBright` (≤ −1,0 dBTP),
  `TestInputLimit`, `roughcut.TestBuildPlanBySound`/`TestCutGridAroundBreath`/`TestTailKeepsTheDecay`, бенчи
  `subtitles.TestRenderSpeedLongSource` (4K 4 мин → рилс ~1 мин, разреженная ≤ 100 с и плотная раскладки, пик RSS
  ffmpeg) и `TestRenderSpeedMemoryHDR` (4K HEVC 10 бит, пик RSS).
- Отбор как у тренера (T3.22). Промпт (`agents/editor/agent.md`, задача отбора в `writeLength`, `selectionCleaning`,
  `readingsCut` в `writeScreenNotes` — кроме `HookOnly`): структура «заголовок → пункты → кульминация (доказательство
  последнего пункта, не резать) → вопрос зрителю и призыв → следующая часть», самопрезентация и «подписывайся» после
  призыва вырезаются, если тренер не просит; связки и реакции отдельной репликой — в `cleanup_words`; чтение заголовка
  раздела («ошибка номер два») — из звука через `remove_words` (не брак, не `cleanup_words`), раздел на нём допустим
  (`placeNotes` → `roughcut.NoteShown` с запасом `NoteCheckSlack`, T3.29); имена, искажённые распознаванием, —
  `fix_words`. Строка чистки — `CleanupLinePrefix` «Почистил ролик — неудачные дубли, подготовка к съёмке и лишние
  вставки» при `cleaning.takes`, иначе `cleanupPrepPrefix` без «неудачных дублей»; чтения заголовков (`remove_words` ≤ 5 слов
  на разделе или перед словом раздела) в «Не вошло» не называются (`droppedRanges`), в `Details` — да; «неудачные дубли» в заголовке — `Result.Retakes`, вырезанный спорный повтор или `Outcome.CleanedTakes`
  (чистка задела фразу из подсказок повторов `writeRepeats`, `cutsRepeats`). `editplan.checkEnding` (`ending.go`,
  только первая версия при `sel.on`, хвост в `cleanup_words` не считается): последний `section`, после него оставленное «коммент…», после него оставленное «подписыв…»/«меня
  зовут», и прямо перед призывом (≤ 10 оставленных слов вопроса) ≥ 8 слов, вырезанных `remove_words`, — строка «Финал: …»
  в `Edit.Details` и `Outcome.endingHint`: `Session.submit` один раз возвращает его модели ошибкой инструмента, не
  тратя попытку; то же решение второй раз принимается. Стык у выреза (`cutGrid.around`): если по звуку осталось тишины
  больше `MaxPause` (Whisper растянул оставленные слова в тишину вырезанного дальше `wordInnerReach` или за середину),
  края ищутся до `minWordSound` внутри слов и разрез может пройти середину слова в тишине; `Service.Cut` тогда отдаёт
  субтитрам слова с обрезанным тихим краем (`trimSilentEdges`: только если в отрезанной части нет окна выше порога речи —
  слово, разрезанное по звуку, по-прежнему пропадает). Проверка — `roughcut.TestCutGridAroundStretchedWords`,
  `TestTrimSilentEdges`, `TestRemapScreenNotesShift`, `TestNoteShownSlack`, `TestServiceCutSectionOnCutReading`,
  `TestServiceCutNoteOnQuietStart`, `editplan.TestSubmitEndingHint`, `TestApplySectionOnCutReading`, `TestCleanedTakes`,
  `TestRolePromptSelectionLikeTrainer`.
- Отбор и склейка (T3.26). `editplan.checkPhraseEnds` (`phraseend.go`, первая версия при `CleansTakes`): `cleanup_words`
  вырезали конец предложения (до знака `roughcut.SentenceEnds`, паузы > `phraseGap` или конца речи), чьё начало
  осталось, — строка «Конец фразы в чистке: …» в `Edit.Details` и `Outcome.tailHint` (`Session.hint`: каждая подсказка
  — `endingHint`, `tailHint` — один раз, без траты попытки, с T3.29 и на последней; две сразу — одна общая фраза
  «отправь то же решение»); предложение целиком (связка, реакция), повтор подряд в конце и слова дубля (`takeWords`) —
  не подсказка. `cleanupFloor` (`checkCleanupFloor`): план меряется с возвращёнными словами дублей (`takes.go`,
  `takeWords` по плану после чистки: ранняя фраза пары `similarPairs` в пределах `maxTakeGap` 20 с, если поздняя
  осталась хотя бы наполовину или всеми значимыми словами; фраза, сказанная заново следующей, если следующая осталась;
  одна копия группы, повторённой подряд внутри фразы, — вырезанная при оставленной другой) — вырезанные дубли не в счёт
  пола. Стык (`speechLevels.silentEdge`): если внутри слова найдено окно речи, а после него тихий отрезок под порогом
  речи (комната, вдох — выше уровня тишины) длиннее `maxQuietEnding` 0,15 с, это не окончание: в `pause`
  (`speechEnd`/`speechStart`) край — речь + 0,15 с, у выреза (`around`: `cutSpeechEnd`/`cutSpeechStart`) — сама речь;
  слово без окна речи (тихое целиком) сохраняет тихий край (раньше одно окно выше пола + 5 dB у края Whisper оставляло
  слово целиком: 0,93 и 0,65 с тишины на стыках). Проверка — `roughcut.TestCutGridAroundRoomInStretchedWords` (и
  заметка на растянутом слове), `TestSilentEdgeQuietEnding`, `TestPauseKeepsQuietEndings`, `TestCutGridAroundQuietWord`,
  `editplan.TestCheckPhraseEnds`, `TestCheckPhraseEndsFailedTake`, `TestSubmitTailHint`,
  `TestApplyCleanupFloorWithoutTakes`.
- Надёжность отбора (T3.29, `internal/editplan`). `placeNotes` (`notesplace.go`, сразу после `buildSized`): элемент
  решения, который проверка app прячет (`NoteShown` с `NoteCheckSlack`), но воркер своим допуском показал бы
  (`NoteShown(…, 0)`), переносится на первое оставленное слово после него (`moveNote`: обе стороны видят его на
  оставленном слове — расхождения app/воркер нет); дальше допуска не переносится (ранний дубль чтения, вырезанный
  пункт). Остальные проверки (`cleanupOf`, подписи, `checkNotesApart`, `checkChanged`) идут на ролике без невидимых
  элементов, и только потом `checkPlaced` отдаёт `hiddenNotesError` (`CheckError.hiddenNotes`; правка, чьим
  единственным изменением были они, — тоже она): по ≤ 3 элементам вид и текст, слово и время, вырезанные слова
  (`cleanup_words`/`remove_words`), ближайшее оставленное слово (описание ≤ 250 символов) и действие (не режется).
  Последняя попытка, не прошедшая только из-за них, — `Session.withoutHidden` (`Input.dropHidden`, `settleHidden`):
  раздел ставится на первое оставленное слово после него (`sectionPlace`: между ними не начинается другой элемент,
  там нет раздела, `checkNotesApart` проходит; строка в `Details`), остальное выбрасывается со строкой
  `hiddenNotesLine` в описании и `hiddenNotesDetails`; иначе причина отказа — настоящая ошибка этой проверки.
  `Session.hint`: подсказки по разу (`hintKinds`: ending, tail, count, fragment; `softRetryHint`) и на последней
  попытке, ходов ≤ `maxSubmits`; решение, на которое выдана подсказка, запоминается (`hintedOutcome`): если
  исправление не прошло последнюю попытку, принимается оно («Принято прежнее решение…»), а не запасной вариант.
  `checkCounts` (`counts.go`, при `sel.on`): оставленное число 2–10 (не перед `measureWords` — целые формы: раз,
  недели, месяцы…), в исходнике после него (≤ 120 с) все порядковые 1…N в начале предложения (`ordinalWords`,
  допускается ведущее «и/а/ну/так/итак»), в ролике — меньше → `countHint` и строка «Структура: …». `checkFragments`
  (`fragments.go`, только правки): от предложения прошлой версии осталось 1–2 слова, вырезано ≥ 3 → `fragmentHint` и
  «Обрывок фразы в правке: …». `fixLines`: исправления слов — одна строка сразу после хука и пунктов, ≤ 4 пар и «и
  ещё N», не сворачивается. «Не вошло» не называет чтение раздела и по месту, где его поставила модель
  (`selection.source`); один перенос элементов не даёт строки «На экране». Проверка — `TestApplyPlacesNotes`,
  `TestSubmitSettlesHiddenNotes`, `TestSubmitHiddenNotesOnlyChange`, `TestApplyHiddenAfterOtherChecks`,
  `TestCheckCounts`, `TestAnnounced`, `TestCheckFragments`, `TestSubmitFragmentHint`, `TestSubmitTailHint`,
  `TestDescribeChangesLimit`.
- Черновик-видео: `teamchat.Notifier` скачивает рилс из S3 в `TELEGRAM_OUTBOX_DIR`, шлёт `sendVideo` от бота
  Монтажёра в «Продакшн» (ссылка на исходник вместо реплая между топиками), удаляет файл. Отправка видео прерывается
  стопом (аренда доставки 20 мин).

### Workflow Монтажёра: команды и агенты (W1.4)

Рядом с продуктовым Монтажёром (его не трогает) — монтаж агентами Claude Code на Mac владельца: `claude` в корне,
`/reel <видео> [подпись]` и `/reel-fix <slug> <правка>` (`.claude/commands/reel*.md` — оркестратор: круги ≤ 3,
validate → render → measure/retranscribe/frames, отчёт `edits/<slug>/report.md`), субагенты `.claude/agents/reel-editor.md`
(пишет `vN/brief.md` и `vN/cut.json`) и `reel-critic.md` (пишет только `vN/review.md`, не читает brief.md и `notes`).
Агенты решают содержание, `cmd/reel` только исполняет и меряет. Документы для агентов — `workflow/editor/`: `style.md` и
`rubric.md` (утверждены владельцем: смысл не менять), `cut.md` (формат `cut.json` — должен совпадать с `reel validate`).
Агенты общаются только файлами каталога прогона `edits/<slug>/` (в `.gitignore`); подпись и правки тренера — данные в
`edits/<slug>/requests.md` (агентам передаётся путь, не текст). Формат `cut.json` (в т. ч. `subtitles[].part`
teaser/main) — общий с `reel validate` (W1.0): меняя одно, меняй другое.

### Workflow Монтажёра (W1)

Прототип рядом с продуктовым конвейером (`agents/editor`, `editplan`, `editor`, `mediaworker`, `make edit` не
трогаются): решения о содержании рилс (что оставить, текст и разбивка субтитров, хук, заголовки, тизер, зумы)
принимают агенты Claude Code и пишут `cut.json`; Go (`cmd/reel`) только исполняет и меряет — **решений о содержании в
Go нет**, механика (точка разреза по звуку, рендер, цвет, громкость, ASS) остаётся кодом. Контракты — `internal/reel`:
типы и Load/Save всех файлов прогона `edits/<slug>/` (`Transcript` = `transcription.Result` + `id` `w<индекс>` и
`segment` слова; `Levels`, `Source`, `Cut`, `Timeline`, `Measure`, `Retranscribe`; запись атомарная, 0600; `LoadCut`
строгий — `DisallowUnknownFields`), `Validate(cut, transcript) []error` (все ошибки сразу, `*FieldError` с путём
поля; лимиты — константы `MinReelDuration`…; хук обязателен, `hook.until` — слово основной части (конец ≤ 3,5 + `HookPhraseSlack` 0,5 с), конец хука
`HookDuration` = clamp(конец until − начало основной части, 2,0, 3,5); субтитр — в своём `part` (`teaser`/`main`,
пусто = main): `from..to` — непрерывный отрезок слов этого part в порядке рилс, через стыки кусков тоже; порядок и
непересечение — внутри part, субтитры тизера первыми; заголовки — на словах основной части, в порядке рилс, по одному,
после `hook.until` и не раньше 2,0 с основной части) и `Preparer` (`reel transcribe`: probe → уровни → Whisper →
transcript.json сразу → luma; существующий transcript.json не перезаписывается без `-force` — id слов общие для всех
кругов: без него досчитываются только недостающие levels.json/source.json, а если есть все три — `ErrTranscriptExists`). В `timeline.json`/`measure.json`/`retranscribe.json` пустые списки — `[]` (`MarshalJSON` с указателем:
`Save(path, &v)`). Пример `workflow/editor/cut.md` — `internal/reel/testdata/plank` (`TestValidateExample`). Новая
подкоманда — свой файл в `cmd/reel` с конструктором `command` (уже в таблице `commands()`), её fx-сборка — свой файл
`internal/reel_<команда>.go` с `DeclareReel<Команда>Options` из `reelOptions(...)` и только нужных модулей (свой
`reel.…Module` в своём файле), `main.go` не меняется.
`roughcut.LevelStats`/`SpeechThreshold`/`HasLevelContrast` экспортированы для `levels.json` (поведение склейки то же).
`reel render` (W1.2, `internal/reel`: `Renderer` в `render.go`, раскладка `layout.go`, тайминг `texts.go`, кадр
`framing.go`) — решений о содержании нет: `Validate` (ошибки — `InvalidCutError`, код 1) → probe (`roughcut.TargetFrameRate`)
→ куски в порядке рилс (тизер первым) режет `roughcut.CutSpan` (тот же `buildIntervals` с `cutGrid`, что у склейки, но
`pieces` и порог `reel.SpeechOptions`, W1.6: начало — `pieceLead`, хвост — `pieceTail`, паузы > `reel.PauseLimit` 0,3 с —
`cutGrid.pause` и `compressSilences`; без контраста — поля 0,12/0,18; `SnapToFrames`); куски подряд по исходнику (`B.from` = `A.to`+1) —
один `CutSpan` и делятся в середине паузы между ними (`splitRun`) → parts/joints (`teaser`/`cut`/`pause`)/words по
кадровой сетке; у слова ещё `heard` — начало звука (`roughcut.Onsets.Start` = `speechStart` не раньше конца прошлого
слова и начала части; без контраста — Whisper), `timeline.words` — по Whisper. Субтитр: от звука первого слова (в своей
part) до звука следующего, если пауза ≤ 0,5 с, иначе конец последнего + 0,3 с, ≥ 0,6 с, не в следующий, у тизера — не
за тизер; под хуком со строками — в своё время под ними (`under_hook: below`, W2.2); хук — с начала основной части
на `HookDuration` (конец на сетке); заголовок — от звука `at` до конца `until`/рилс, начало под хуком → конец хука.
Рендер — `subtitles.BurnExplicit` (`ExplicitDocument`: стиль тренера `DefaultStyle` — с W2.2 `ExplicitStyle`,
`SUBTITLES_STYLE_FILE` игнорируется с warn; тексты как есть — без `fixOrthography`/`censor`/
группировки, экранирование `escapeText`, `\q2`; субтитры `Main` с `\fscx` для длинной строки, `\fad` — каждой при
`subtitle_reveal: words`, иначе после зазора; заголовок — `Section`, `\an8` в `titlePlaceOf`: above — низ на
`section.margin + size`, верх не выше низа верхней строки + `hook.gap`, не влез — одновременные субтитры опускаются
(`MarginV`, зазор стиля); below — под фактическим числом строк одновременных субтитров + `hook.gap`; хук —
`selectEventsOf` со сдвигом `selectTimes.offset` или статично в конечной позиции анимации; `topbarEvents`, невалидный
текст — warn) поверх `ffmpeg.Cut` с `Framing` (`FrameSpan`: масштаб части 1,0–1,6, на время хука — `hook.zoom` вместо
него, смена масштаба в конце хука переносится на стык ближе `reel.HookZoomSnap` 0,3 с, иначе при другом зуме — warn
«посреди фразы»; окно — `zoomWindow`; масштабы округляются до 0,05 — своя копия crop+scale на каждый, `overlay` с
`enable`; ч/б тизера — `hue=s=0` после grade), grade по яркости исходника (`reel.fitGrade`, W2.2), denoise, `LoudnessTarget` −15
(`reel.RenderLoudness`). `ffmpeg.groupSegments` не объединяет кусок, идущий в исходнике назад (тизер с конца,
перестановка), с предыдущим: свой вход, `mergeGroups` такие стыки не сливает (входов больше лимита памяти —
`ffmpeg.CutInputs`, warn с числами). Старый `timeline.json` удаляется до рендера, новый пишется после `reel.mp4`;
громкость — замер готового файла. `cut.json` не читается — код 3, не разбирается — код 1. Проверка —
`reel.TestRenderWithFFmpeg` (синтетика: порядок частей по яркости, ч/б тизер, зум, текст в верхней трети, −15 ± 0,5,
кадры = длина, субтитр под хуком), `TestBuildLayout*`, `TestSubtitleTimes`, `TestUnderHook`, `TestHookZoomOf`,
`subtitles.TestExplicitTitlePlaces`/`TestExplicitEscaping`, `ffmpeg.TestFramingGraph`, `roughcut.TestCutSpan`/`TestOnsets`.
- Анимации reel render (W1.5) — механика, решений нет; только в explicit-пути (`BurnExplicit`, продуктовый
  `BurnSubtitles` не меняется). `subtitles.ExplicitHook.Typewriter` (`explicit_anim.go`: `typewriterSteps` — событие на
  букву, всё набрано за min(`typewriterTyping` 1,2 с, 60 % хука), потом курсор мигает по 0,4 с, последнее событие —
  `\fad` выхода, шаг мигания, после которого осталось бы меньше `hook.fade`, тянется до конца хука; `typedText` — в
  каждой строке все буквы и два «|»: скрытый в начале (центровка) и курсор после набранного, ненабранное —
  `\alpha&HFF&`, поэтому буквы не сдвигаются; `\q2` — libass не переносит; место и масштаб — `selectionOf` строк с
  обоими «|» (`cursorWords`), от него же свободная зона линий скорости). Известное (проверить глазами): кернинг
  букв у курсора может чуть сдвигать набранное, пропорциональные цифры Manrope — дрожание правого края таймкода. `ExplicitHook.SpeedLines` (`explicit_overlay.go`: `speedLineEvents` — слой 1, набор из 20 клиньев
  `\p1` каждые 0,08 с за первую 1 с хука, последние 0,3 с `\1a` к FF; клин — от края кадра к хуку, конец не ближе
  `clearDistance`: круг 40 % ширины и рамка хука + 24 px; случайность — детерминированный `noise`). `ExplicitData.Camera`
  (тизер, `reel`: 0…`mainStart`) → `cameraEvents`: стиль `Main` (Manrope, тень стиля), 38 px; «● REC» (красная точка —
  вектор) и таймкод `00:00:00.000` 20 раз в с под верхней строкой (`cameraRows`: низ полосы + `hook.gap`), «4K 30» и
  батарея строкой ниже (над субтитрами 455), уголки кадра (48/120 px от краёв), рамка AF с центром (540, 760) — под
  субтитрами, а не в центре верхней половины (там субтитры и REC), «ISO 200 1/60 F1.8» над нижней зоной Instagram;
  тексты — константы. `ExplicitSubtitle.Reveal` (`revealLines`): строка видна сразу с `\1a`/`\4a` на 65 % прозрачнее
  стиля, каждое слово с буквой или цифрой (`RevealWords`; «—» берёт вид слова перед ним) — `\t(t,t+80,…)` к стилю от
  `heard` своего слова (с W2.2 — на 45 % прозрачнее, `revealAlpha`); сказанное до начала субтитра — сразу непрозрачно. `reel.subtitleHeard` — `heard`
  и текст слов `from..to` в порядке рилс в своей part, `revealTimes` — по порядку; при другом числе слов —
  `alignReveal` (W1.6: слова сверяются по буквам; дефисное слово текста = 2 слова Whisper — его части до и после
  дефиса, и наоборот; не совпало — равномерно от первого до последнего с warn); `warnConfig`
  — порядок по срезу. Проверка — `subtitles.TestRevealLines`, `TestTypewriterSteps`, `TestTypedText`,
  `TestExplicitTypewriterHook`, `TestSpeedLinesGeometry`, `TestSpeedLineEvents`, `TestCameraEvents`,
  `TestCameraItemsPlaces`, `reel.TestRevealTimes`, `TestSubtitleHeard`, `TestUnderHook`, с ffmpeg —
  `reel.TestRenderAnimationsWithFFmpeg` (пиксели: хук в первом кадре набран меньше, чем в конце; белое у краёв в
  первые 0,5 с хука и нет после 1,5 с; красная точка REC на тизере; время рендера — в логе, как и у
  `TestRenderWithFFmpeg`).
- reel measure/retranscribe/frames (W1.3) — данные контролёра, решений нет. `Measurer` (`measure.go`, чистые функции —
  `levelscan.go`): `reel.SpeechThreshold` — порог render (`SpeechOptions` от floor/loud `levels.json`, W1.6) и уровень
  окончания (`SpeechLevel.Ending`), сдвинутые на громкость рилс − громкость исходника (`transcript.json`), иначе по
  уровням рилс (`roughcut.LevelStats`), без контраста — `NoThreshold` (пауз нет,
  `speech_at_cut` false, начало слова — по Whisper); источник — `threshold_source` (`source_shifted`/`reel`/`none`).
  `FindPauses` — тишина > `MinPause` 0,25 с между первым и последним окном речи, без тихих окончаний по краям
  (`withoutEndings`: окна над `Ending`, ≤ `roughcut.MaxQuietEnding`); щелчок ≤ 2 окон и всплеск, не
  задевающий ни одного слова timeline ± `WordMargin` 50 мс (вдох), её не рвут; `JointLevels` — максимум окон
  ±`JointReach` 30 мс; `SoundOnset` — подъём звука у начала слова ±`OnsetReach` 0,3 с, не раньше конца слова перед ним;
  лаг субтитра — по `cut.subtitles[i].from` с его `part` (тизер повторяет слова), заголовка — по `at`; `onset`
  `sound`/`whisper`/`none` — как найдено начало (лаг по Whisper — не доказательство); субтитр `under_hook: below` —
  лаг как у любого (поле переносится в measure; `hidden` старого timeline — без лага, `none`); стык с `src_before` = `src_after`
  (± 20 мс, `reel.SameSource`) — `same_source: true` (смена зума, не склейка; подпись кадра `zoom`); громкость —
  `ffmpeg.Runner.MeasureLoudness`. `Retranscriber` (`retranscribe.go`, `align.go`, `numbers.go`): Whisper по reel.mp4
  после чтения файлов; `Normalize` (строчные, ё→е, дефисы — пробелы, без пунктуации), `foldNumbers` (числительные
  0–100 с родительным, составные «двадцать пять», порядковые 1–10, окончания после цифр «2-й» → цифры; `number: true`
  у различия с числом), выравнивание — Левенштейн по токенам, замена стоит 2·(1 − сходство символов), `match` — доля
  совпавших задуманных, `near_joint` ≤ 0,5 с. `Framer` (`frames.go`, `sheet.go`): `ffmpeg.Runner.Frame` — кадр RGB24
  360×640, показанный в момент (`frameSeek`: начало кадра floor(t·fps) − ¼ кадра), pad, автоповорот, тонмаппинг HDR,
  подпись drawtext шрифтом по имени (ffmpeg запускается в каталоге шрифтов, текст подписи — только
  `[A-Za-z0-9 .,+#()-]`); лист собирается в Go — ≤ `MaxSheetFrames` 12 (2 строки по 6), страницы `<вид>-2.png`…;
  стык — кадры t − 1/fps (`before`) и t (`after`); момент за концом — последний кадр с предупреждением и своим временем
  в подписи; `-at` на круге с готовыми листами (есть `overview.png`) делает только `extra*.png`; без drawtext или
  шрифта — без подписей с предупреждением. Проверка с ffmpeg — `TestMeasureWithFFmpeg`, `TestFramesOfRoundWithFFmpeg`,
  `TestFramesCaptionsWithFFmpeg`, `TestFramesJointSidesWithFFmpeg`, `TestFramesOfSourceWithFFmpeg`,
  `TestFramesOfRotatedSourceWithFFmpeg`, `ffmpeg.TestRunnerFrameAndLoudness`; без ключа — `TestRunRetranscribeWithoutKey`.
- Порог речи и стыки reel (W1.6, по первому живому прогону: чистый исходник, комната на 62 dB ниже речи, порог
  по доле диапазона — на 37 dB ниже, вдохи и комната между фразами — «речь»: хвосты до растянутого конца слова, несжатые
  паузы 0,7–1,2 с, начало куска посреди вдоха). `roughcut.SpeechOptions{BelowLoud}` — порог не ниже `loud − BelowLoud`
  (`reel.SpeechBelowLoud` 21 dB: вдохи и шумы между словами на живом исходнике — 20,6–40 dB под громкой речью, вдох
  на стыке — 21,9, пик любого слова — не ниже 15,5 dB под ней; под порогом 34 из 36 вдохов, у порога склейки — 7);
  нулевые опции — порог склейки, продукт не меняется. `speechLevels.ending` — порог склейки: окна над ним сразу за
  речью — её тихое окончание (`withEnding`, ≤ `maxQuietEnding` 0,15 с) в `heardEdge`/`silentEdge`; у склейки `ending` =
  `threshold`, ничего не меняется. `cutGrid.pieces` (только `CutSpan`): `pieceLead` — тихий кадр за
  `PadBefore`…`leadMin` до звука первого слова (`cutSpeechStart` до `minWordSound` внутри слова, не раньше
  `removedBorder`) — вдох под порогом дальше `PadBefore` от звука не входит; `pieceEnd` — у части, за которой в рилс идёт
  другая (и у куска до конца исходника, например тизера с конца), `pieceTail`: tailMin…tailMax после звука последнего
  слова (`cutSpeechEnd`, не по концу Whisper); у последней части рилс (`SpanData.LastInReel`) — `edgeTail` после звука
  (затухание, без растянутой Whisper комнаты); `pauseEdges` — края паузы до `minWordSound` внутри слов и до соседнего
  слова, без ограничения серединой (раскладка отдаёт слово ближайшему интервалу); `compressSilences` — любая тишина
  внутри интервала (и внутри растянутого слова Whisper) > MaxPause сжимается до `breathPause`. Тишина — окна не-речи по
  `roughcut.HeardSpeech`, общей с measure: щелчок ≤ `MaxClick` 2 окон и всплеск вне слов куска ± `BurstWordMargin`
  0,05 с — не речь, всплеск ближе `speechHole` к речи (смычка, взрыв согласного) — речь. Тихое слово (`quietWord`:
  середина в тишине, ≥ `minWordSound` окон над `ending` в ней, их больше, чем окон над порогом во всём слове — края
  Whisper могут заходить в соседнюю речь, громкое растянутое слово с вдохом — не тихое) остаётся, тишина по обе стороны
  сжимается отдельно (`aroundQuietWords`). `levels.json`: `threshold` — порог reel, `ending` — порог склейки; measure и
  render пересчитывают порог из `floor`/`loud`, так что старый `levels.json` даёт тот же. measure: `SoundOnset` с
  `SpeechLevel` — тихое начало над `Ending` (≤ 0,15 с) — часть звука, как `Onsets.Start`. render: warn, если пик слова
  рилс (не короче `shortestTimedWord` 0,05 с) ближе `reel.NearThreshold` 3 dB к порогу (`quietWords`, число и id).
  Проверка — `roughcut.TestCutSpanBreaths`, `TestQuietEndingWithReelThreshold`, `TestCompressSilencesQuietWord`,
  `TestCompressSilencesBursts`, `TestSpeechOptionsThreshold`, `reel.TestBuildLayoutReelEnd`, `TestRenderAndMeasureAgree`
  (render без пауз и речи на стыках по порогу measure), `TestFindPausesWithoutEndings`, `TestSoundOnsetQuietStart`,
  `TestSpeechThreshold`, `TestQuietWords`, `TestRevealTimes`.
- Хук-зацепка и читаемость reel (W2.2, по живому прогону 04.12 против эталона тренера). Контракт: `opening.hook.lines`
  0–3 (пусто — хук без цветного текста: `animation` только `none`, `speed_lines` false; `until`/`zoom` — время и
  крупный план; render не рисует хук, субтитры на обычном месте); `titles[].kind: topic` — не больше одного, первым,
  ≤ `MaxTopicLines` 3 строк, `at` после `hook.until` (может начаться под хуком — показывается с его конца, правило
  2,0 с — не для темы), на экране ≥ `MinTopicShown` 1,5 с после хука по словам (`checkTopicShown`; measure — лаг темы
  от max(звук `at`, конец хука), `lagFrom`); `checkHook` — одна
  ошибка на поле `animation`;
  `subtitle_reveal` пусто = `phrase` (`SubtitleReveal.ByWords`); `cut.md` и `testdata/plank` (субтитр под хуком,
  хук без строк с темой — `TestValidateExample`) — в паре с validate. Субтитры под хуком — в своё время
  (`underHook` → `BelowUnderHook`, `shifted`/`hidden` и `MinShiftedShown` удалены; measure — лаг как у любого
  субтитра). explicit-путь (`subtitles.ExplicitStyle`: продуктовый `DefaultStyle`/`style.yaml` не меняются): хук и тема
  ×1,25 (`explicitHookGrowth`, кегль 153), поля 54 px (строка ≤ 90 % ширины), `HookStyle.widthFactor` 0,82 — libass
  рисует Fira ExtraBold уже, чем дают advances (`hookTextWidth`; в продукте 0 — без поправки); мягкая тень — тёмная
  размытая копия текста (`shadowTags`: 65 %, `\blur6`, сдвиг 4 px) перед ним у still/select/typewriter.
  `textBlock`/`blockOf` (`explicit_hook.go`): низ хука (и темы) — всегда в верхних `explicitTextBottom` 38 % кадра
  (над лицом), при субтитрах одновременно с ним — ещё место под их фактическим числом строк + `hook.gap`; хук
  поднимается до верхней строки + gap, потом уменьшается масштабом; субтитры — `hook.gap` под ним
  (`textBlock.subtitles`, не выше `margin_top`). `shadowStyle` гасит и `Hook.Highlight`.
  Тема (`ExplicitTitle.Topic`) — статично стилем хука с тенью (`topicEvents`), субтитры под ней. Линии скорости не
  заходят на лицо: `faceExit` — бокс 22–78 % ширины × 30–60 % высоты (+ pad). Проявление слов — `revealAlpha` 0x73
  (видимость ≈ 55 %). Цвет кадра: `reel/grade.go` — копия подбора `mediaworker` (без импорта и конфига):
  `fitGrade(light, zoomShare)` (тень верха `topFor`: ≥ 30 %, верх темнее низа на `topGap` 16, ≤ 0,7, пол средней 96;
  `fitTops` — тень кусков с зумом `ZoomTop` по окну зума до `zoomedFloor`, не темнее кусков без зума больше
  `maxZoomedDrop` 6; кривая — самая слабая до −0,5 EV к средней рилса 99). Доля и масштаб зума — `framingZoom`
  (Framing: масштабы > 1 по 0,05, окно — самого частого); luma — `source.json`, а при кусках с зумом — замер
  `MeanLuma` с окном зума (общий `measureLuma` с `transcribe`), ошибка — `source.json` без окна или пресет −0,3 EV/30 %;
  исходник шире 9:16 (pad) — тень как задана. `ffmpeg.cutPictureGraph`: у Framing тень `ZoomTop` — по его спанам с
  масштабом > 1 (`spansEnable`; продуктовый `Cut.Zoom` не меняется). Строка «Цвет кадра» (`gradeNote`, с долей зума и
  верх/низ кусков без зума и с зумом) — в лог render; 153/130/96 → оценка 79/120/95 (эталон 78/124/94). Стыки: `roughcut.JointEnding` — тихое окончание над `ending` после смычки ≤ `JointEndingHole` 60 мс до
  `MaxJointEnding` 0,3 с (без смычки — как раньше, ≤ 0,15 с) в `pieceTail`/`pieceLead` (`jointEdge`: и от последнего
  окна речи внутри слова), в паузах внутри куска (`pauseEdges` при `pieces`, `silenceCut`) и в measure
  (`withoutEndings`); не дальше `removedBorder` вырезанного слова. Проверка — `TestValidate` (пустой хук, topic),
  `TestUnderHook`, `subtitles.TestExplicitHookBlock` (хук 1–3 строки × субтитр 1–2), `TestExplicitHookBlockAlone`,
  `TestExplicitTopic`, `TestExplicitStyle`, `TestSpeedLinesGeometry` (не на лице), `TestRevealVisibility`,
  `TestExplicitBlockOverFace`, `reel.TestFitGrade`, `TestFitGradeZoom`, `TestFramingZoom`,
  `ffmpeg.TestFramingInCutGraph`, `roughcut.TestCutSpanQuietEndingAfterClosure` (и пауза внутри куска),
  `TestJointEndingNotIntoRemoved`, `TestJointEnding`, `TestFindPausesWithoutEndings`, с ffmpeg — `TestRenderWithFFmpeg`
  (субтитр под хуком: полоса от его отступа после ухода рамки select — `subtitles.SelectFrameGone`), `TestRenderGradeWithFFmpeg` (светлый верх →
  верх темнее низа > 10 и без зума, и с зумом 1,3).

### База знаний

`internal/knowledge`: извлечение текста (`extract/`: md/txt/docx/pdf с защитой от вредоносных PDF, фикстуры в `testdata/`)
→ чанкинг (`chunk/`) → эмбеддинги OpenAI (`providers/embeddings`) → pgvector. Загрузка и управление — через CLI `cmd/kb`,
поиск для агентов — инструмент `search_knowledge_base` (`knowledge/kbtool`).

### CI (`.github/workflows/ci.yml`)

- Ветка должна содержать актуальный `main` (иначе rebase).
- Номер новой миграции должен быть **больше** последнего в `main`: golang-migrate молча пропускает миграции с
  меньшим номером. После rebase перенумеруй миграции.
- На ветках `feature/**`, `fix/**`, `refactoring/**` CI сам коммитит `go mod tidy`. На других ветках неаккуратный
  `go.mod` роняет сборку.
- `compose-smoke` поднимает стек и проверяет, что наружу опубликованы только `app` и `postgres` на `127.0.0.1`.
  Не публикуй другие порты в `docker-compose.yml`.
