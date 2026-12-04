# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

Документация проекта — `docs/README.md` (карта: состояние продукта, план, бэклог, установка). Монтажёр — `docs/EDITOR-WORKFLOW.md`.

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
`redis`, `s3` на RustFS, `telegram-bot-api` под профилем `telegram`; образ `media` с ffmpeg — для `transcribe` и
ffmpeg-тестов в CI). Запуск локально и на хосте — в README.md.

## Команды сверх AGENTS.md

```bash
go test -race -run TestName ./internal/agents/          # один тест
make up && make test-integration                        # интеграционные тесты против compose-postgres (+ одноразовые Redis и RustFS)
make s3-test-up / make s3-test-down                     # одноразовый RustFS для тестов вручную (так же redis-test-up/down)
FFMPEG_TESTS_REQUIRED=1 go test -run TestRunner ./internal/providers/ffmpeg/  # без ffmpeg тесты иначе скипаются
make agent-run AGENT=<name> PROMPT="..."                # прогнать одного агента в compose (нужен ANTHROPIC_API_KEY)
make kb-ingest KB_PATH=./kb/brand KB_KIND=brand         # база знаний в образе (KB_HOST=1 — go run): также kb-search / kb-delete / kb-reembed
make transcribe ARGS="-in video.mp4"                    # нужен ffmpeg и OPENAI_API_KEY
make reel ARGS="transcribe -in edits/x/src.mov -out edits/x"   # инструменты Монтажёра W1 (help — список команд)
make reel ARGS="measure -dir edits/x/v1"                        # measure.json; так же retranscribe, frames [-at T,…]
FFMPEG_TESTS_REQUIRED=1 go test -run TestHookWidthWithFFmpeg ./internal/subtitles/  # ширина хука в libass
```

- `make lint`/`make fmt` идут через `scripts/golangci-lint.sh` (запиненная версия), а не через глобальный бинарь.
- Интеграционный тест: в имени есть `Integration`, первой строкой вызывает `pgtest.Connect(t)`. Без `INTEGRATION=1`
  он скипается; с ним получает отдельную свежую БД со всеми миграциями (можно `t.Parallel()`). Redis — через
  `redistest.Connect(t)` (свой префикс ключей), S3 — через `s3test.Connect(t)` (свой бакет на тест, одноразовый
  RustFS из `make s3-test-up` на `127.0.0.1:9100`, вне compose-проекта).

## Архитектура

### Несколько бинарей — один fx-граф по частям

`internal/` собирает наборы fx-модулей под каждую точку входа:

| Бинарь | Сборка | Что внутри |
|---|---|---|
| `main.go` (сервис) | `internal/app.go: DeclareApplicationOptions` | все провайдеры + health/readiness + agents + gateway + tasks + teamchat + HTTP-сервер (последним) |
| `cmd/agent-run` | `DeclareAgentRunOptions` | postgres + anthropic + embeddings + llmusage + knowledge + kbtool + ideas.ToolModule + agents, без HTTP |
| `cmd/kb` | `internal/kb.go: DeclareKBOptions` / `RunKB` | postgres + embeddings + knowledge + kbcli |
| `cmd/transcribe` | `internal/transcribe.go` | ffmpeg + whisper + transcription; логи в stderr, JSON в stdout |
| `cmd/reel` (`make reel`) | `internal/reel.go: reelOptions` + `internal/reel_<команда>.go: DeclareReel<Команда>Options` | `reel <команда>`: `transcribe` (`reel_transcribe.go`) — ffmpeg + whisper + transcription + `reel.PrepareModule`; `validate` — без fx; `render` (`reel_render.go`) — ffmpeg + subtitles + `reel.RenderModule` (`config.ParseReelRender`); `measure`/`frames` (`reel_measure.go`, `reel_frames.go`) — ffmpeg + `reel.MeasureModule`/`FramesModule` (конфиг `ParseSubtitlesCommand`), `retranscribe` — как `transcribe` + `reel.RetranscribeModule`; логи в stderr, сводка в stdout; коды выхода: 1 — cut.json невалиден, 2 — командная строка, 3 — сбой |
| `cmd/migrate` | вне fx (`internal/migrator`) | — |

Долгие CLI-команды (`kb`, `transcribe`, `reel`) выполняются **между** `app.Start` и `app.Stop` или вовсе без `Start`, а не в
start-хуке, чтобы их не ограничивал `APP_START_TIMEOUT`. Новую команду строй так же. Таймауты старта и остановки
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
  за Монтажёра и Дизайнера пока отвечает `teamchat` фиксированным текстом (`stubTexts`; у Монтажёра — `editingPausedText`
  и на реплай, в том числе на старый видео-черновик: правки нет). Шлюз не скачивает ни одного файла
  (`Handler.WantsMedia` — всегда false): видео любому боту — `editingPausedText`, голосовые и видеокружки принципиально
  не обрабатываются (тренер диктует текст), фото и аудио — пока; на всё это честный ответ (раздел «Монтажёр» ниже).
- `tasks.Executor` возвращает `tasks.Output` (текст и, для видео-черновика, ключ видео в S3 — `task_versions.media_key`;
  видео-черновиков после W3.1 никто не делает, поддержка в `tasks` осталась).
  Агентов маршрутизирует `tasks.RoutingExecutor`: модуль отдаёт `tasks.Route{Agent, Kind, Executor}` в fx-группу
  `tasks.RoutesGroup` (`fx.ResultTags`), декорировать `tasks.Executor` не нужно. Маршрут агента и вида задачи важнее
  маршрута агента; пустой `Kind` — все задачи агента. Сейчас: `marketer`/`idea` → `ideas.Executor`, остальное —
  `AgentExecutor`. Маршрут модуля — экспортируемая опция (`ideas.Route`) внутри его `Module`; `internal.TestTaskRoutes`
  собирает настоящий `ideas.Module` и проверяет группу. Тест может подменить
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
  открепление старого. Тексты: приветствия «Исходников» и «Продакшна» говорят, что монтаж в чате на доработке; текстовые
  черновики — ответом в топике запроса (обычно «Планёрка»). `gateway.ErrNoRights` — честный ответ и «Техничка». Автопубликации при старте нет.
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
  `ideas.Executor`: модель отвечает финальным инструментом `submit_idea` (сессия в контексте — `ideas.WithSession`),
  карточка проверяется (`ValidateCard`) и хранится полями в `idea_cards` по версии, текст черновика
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

### Монтажёр (W3.1: продуктовый конвейер удалён)

Монтаж рилс — workflow агентов Claude Code (`/reel`, разделы ниже); перенос его в продукт (Telegram) — отдельная
задача позже. Продуктовый Монтажёр (`agents/editor`, `editplan`, `editor`, `editlocal`, `mediaworker`, `media`,
`cmd/media-worker`, `cmd/edit-local`, `cmd/roughcut`, `cmd/subtitles`, `make edit`, сервис `media-worker`, переменные
`EDITOR_*`/`MEDIA_*`/`MEDIA_WORKER_*`/`REELS_HANDLE*`/`REELS_END_CARD`) удалён. В Telegram бот Монтажёра остаётся (токен,
роль, приветствия): на видео (любому боту, подпись не упоминается), текст и реплай Монтажёру, реплай на его сообщение
с упоминанием другого бота (`ReplyToRole` — до `revise`) — `teamchat.editingPausedText` без скачивания и задачи,
«Правки» под старым видео-черновиком — тот же текст, решение по нему уходит в «Продакшн»
(`Notifier.productionTopicID`). Задачи `editor` (оставшиеся в очереди) — маршрут `teamchat.EditorRoute`:
`PermanentError` с тем же текстом, без модели (`internal.TestTaskRoutes`). После деплоя W3.1 — `/onboard`. Таблицы задач и `task_versions.media_key` в БД остались (миграции не трогаются),
`pilot` считает и старые задачи `editor`. `internal/roughcut`, `internal/subtitles`, `internal/providers/ffmpeg` —
библиотеки `reel render`.

W3.2 (мёртвый код после W3.1): удалено всё, что не вызывается из живых корней (`main.go`, `cmd/agent-run`, `cmd/kb`,
`cmd/transcribe`, `cmd/reel`, `cmd/migrate`) реальными вызовами — регистрация в fx или приведение к интерфейсу не
считается. `roughcut` — только `CutSpan` (`buildIntervals` с `cutGrid` всегда в режиме кусков рилс, `snapToFrames`),
порог речи (`LevelStats`, `SpeechThreshold`, `SpeechOptions`, `HeardSpeech`, `JointEnding`, `Onsets`) и частота кадров
(`framerate.go`); без `Plan`/`BuildPlan*`, дублей, правок, тренировок, заметок, `RemapTranscript`, `config.RoughCut`.
`subtitles` — только explicit-путь (`BurnExplicit`): без `BurnSubtitles`/`CreateSubtitles`, орфографии, цензуры,
группировки фраз, акцентов, заметок, ника и карточки; `Style` без YAML (`style.yaml` и `SUBTITLES_STYLE_FILE` удалены,
у полей стиля только то, что читает explicit-путь; `DefaultStyle` по-прежнему строится от `PhraseStyle`);
`CheckTopbar` перенесён сюда из удалённого `internal/editjob` (`CheckHandle` удалён). `providers/ffmpeg` — без
`RenderSegments`, `ExtractAudio` (есть `ExtractAudioMeasured`) и `Cut.Zoom` (зум у стыков продукта; зум рилс —
`Cut.Framing`). Оставлены намеренно: `gateway.SendMedia` и видео-черновики в `tasks` (`media_key`, `DeferredError`,
`Service.Wake`) — для переноса монтажа в бот; `ideas.ListForPlan`/`MarkPlanned` — для `/plan`; S3-провайдер;
`pgtest`/`redistest`/`s3test`; `subtitles.SelectFrameGone` (его зовёт `reel.TestRenderWithFFmpeg`). Чтение поправок
тренера (`knowledge.FindSimilarCorrections`, `FormatCorrections`) удалено, сохранение (`SaveCorrection`) и `Reembed`
остались.
S3 (`providers/s3`, RustFS в compose, проверка в `/readyz`) остался, хотя приложение им сейчас не пользуется.

### Workflow Монтажёра: команды и агенты (W1.4)

Монтаж агентами Claude Code на Mac владельца (продуктовый Монтажёр удалён в W3.1; обзор — `docs/EDITOR-WORKFLOW.md`): `claude` в корне,
`/reel <видео> [подпись]` и `/reel-fix <slug> <правка>` (`.claude/commands/reel*.md` — оркестратор: круги ≤ 3,
validate → render → measure/retranscribe/frames, отчёт `edits/<slug>/report.md`), субагенты `.claude/agents/reel-editor.md`
(пишет `vN/brief.md` и `vN/cut.json`) и `reel-critic.md` (пишет только `vN/review.md`, не читает brief.md и `notes`).
Агенты решают содержание, `cmd/reel` только исполняет и меряет. Документы для агентов — `workflow/editor/`: `style.md` и
`rubric.md` (утверждены владельцем: смысл не менять), `cut.md` (формат `cut.json` — должен совпадать с `reel validate`).
Агенты общаются только файлами каталога прогона `edits/<slug>/` (в `.gitignore`); подпись и правки тренера — данные в
`edits/<slug>/requests.md` (агентам передаётся путь, не текст). Формат `cut.json` (в т. ч. `subtitles[].part`
teaser/main) — общий с `reel validate` (W1.0): меняя одно, меняй другое.
Хук и тема (W2.1): хук — первые 2–3 с, только зацепка (тизер, цветной текст с субтитрами под ним или её фраза с
субтитрами — `opening.hook.lines: []`), с темой может быть не связан; тема — после хука (`titles[].kind: topic` и/или её
фраза; после тизера тема — `opening.hook.lines` с `select_box`). `/reel <видео> [подпись] [хук: <текст>]` (маркер `хук:`
с двоеточием, любой регистр; подписи может не быть) и `хук:` в правке `/reel-fix` пишут раздел `# Хук от тренера` в
`requests.md` (её слова или «нет»; правка дописывает новый раздел, действует последний; данные тренера в `requests.md` —
в блоках ```` ```text ````, разделы ищутся по заголовкам вне блоков); монтажёр выполняет его дословно и пишет в
`brief.md` «Хук: задано → сделано». Субтитры есть всегда, пока тренер говорит (и под хуком), кроме дословного повтора
цветным текстом; по умолчанию `subtitle_reveal: phrase`. Рубрика: C7 — хук тренера не выполнен, C8 — речь без субтитров
(по `timeline.json`), H8 — текст плохо читается по кадрам; H2 — хук не цепляет («не о теме» — не находка), M4 — нет темы
после хука.

### Workflow Монтажёра (W1)

Прототип (продуктовый конвейер `agents/editor`, `editplan`, `editor`, `mediaworker`, `make edit` удалён в W3.1): решения о содержании рилс (что оставить, текст и разбивка субтитров, хук, заголовки, тизер, зумы)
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
`cutGrid.pause` и `compressSilences`; без контраста — поля 0,12/0,18; `snapToFrames`); куски подряд по исходнику (`B.from` = `A.to`+1) —
один `CutSpan` и делятся в середине паузы между ними (`splitRun`) → parts/joints (`teaser`/`cut`/`pause`)/words по
кадровой сетке; у слова ещё `heard` — начало звука (`roughcut.Onsets.Start` = `speechStart` не раньше конца прошлого
слова и начала части; без контраста — Whisper), `timeline.words` — по Whisper. Субтитр: от звука первого слова (в своей
part) до звука следующего, если пауза ≤ 0,5 с, иначе конец последнего + 0,3 с, ≥ 0,6 с, не в следующий, у тизера — не
за тизер; под хуком со строками — в своё время под ними (`under_hook: below`, W2.2); хук — с начала основной части
на `HookDuration` (конец на сетке); заголовок — от звука `at` до конца `until`/рилс, начало под хуком → конец хука.
Рендер — `subtitles.BurnExplicit` (`ExplicitDocument`: стиль тренера `DefaultStyle` — с W2.2 `ExplicitStyle`,
тексты как есть, экранирование `escapeText`, `\q2`; субтитры `Main` с `\fscx` для длинной строки, `\fad` — каждой при
`subtitle_reveal: words`, иначе после зазора; заголовок — `Section`, `\an8` в `titlePlaceOf`: above — низ на
`section.margin + size`, верх не выше низа верхней строки + `hook.gap`, не влез — одновременные субтитры опускаются
(`MarginV`, зазор стиля); below — под фактическим числом строк одновременных субтитров + `hook.gap`; хук —
`selectEventsAt` со сдвигом `selectTimes.offset` или статично в конечной позиции анимации; `topbarEvents`, невалидный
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
- Анимации reel render (W1.5) — механика, решений нет; только в explicit-пути (`BurnExplicit`). `subtitles.ExplicitHook.Typewriter` (`explicit_anim.go`: `typewriterSteps` — событие на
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
  `threshold`, ничего не меняется. `cutGrid` (`CutSpan`): `pieceLead` — тихий кадр за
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
  субтитра). explicit-путь (`subtitles.ExplicitStyle` поверх `DefaultStyle`): хук и тема
  ×1,25 (`explicitHookGrowth`, кегль 153), поля 54 px (строка ≤ 90 % ширины), ширина строки — сумма advances Fira ExtraBold
  без поправки (`hookTextWidth`; W2.3 убрал `widthFactor` 0,82 W2.2 — калибровка по уже ужатой строке); мягкая тень — тёмная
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
  масштабом > 1 (`spansEnable`). Строка «Цвет кадра» (`gradeNote`, с долей зума и
  верх/низ кусков без зума и с зумом) — в лог render; 153/130/96 → оценка 79/120/95 (эталон 78/124/94). Стыки: `roughcut.JointEnding` — тихое окончание над `ending` после смычки ≤ `JointEndingHole` 60 мс до
  `MaxJointEnding` 0,3 с (без смычки — как раньше, ≤ 0,15 с) в `pieceTail`/`pieceLead` (`jointEdge`: и от последнего
  окна речи внутри слова), в паузах внутри куска (`pauseEdges`, `silenceCut`) и в measure
  (`withoutEndings`); не дальше `removedBorder` вырезанного слова. Проверка — `TestValidate` (пустой хук, topic),
  `TestUnderHook`, `subtitles.TestExplicitHookBlock` (хук 1–3 строки × субтитр 1–2), `TestExplicitHookBlockAlone`,
  `TestExplicitTopic`, `TestExplicitStyle`, `TestSpeedLinesGeometry` (не на лице), `TestRevealVisibility`,
  `TestExplicitBlockOverFace`, `reel.TestFitGrade`, `TestFitGradeZoom`, `TestFramingZoom`,
  `ffmpeg.TestFramingInCutGraph`, `roughcut.TestCutSpanQuietEndingAfterClosure` (и пауза внутри куска),
  `TestJointEndingNotIntoRemoved`, `TestJointEnding`, `TestFindPausesWithoutEndings`, с ffmpeg — `TestRenderWithFFmpeg`
  (субтитр под хуком: полоса от его отступа после ухода рамки select — `subtitles.SelectFrameGone`), `TestRenderGradeWithFFmpeg` (светлый верх →
  верх темнее низа > 10 и без зума, и с зумом 1,3).
- Правки render и замеров по живому прогону 04.12 (W2.3). Ширина хука и темы: поправка `widthFactor` убрана — libass
  рисует строку на 0,99–1,01 суммы advances (Mac: 16 заглавных при 88 % — оценка 895 px, нарисовано 886; CI:
  1,004–1,007); 0,82 W2.2 снято со строки, уже ужатой до 82 %: render считал, что строка влезает, libass молча переносил
  её в третью строку; масштаб подбирается с запасом `explicitWidthMargin` 1,01 (`HookStyle.fitMargin` в `fitScaleOf`,
  в продукте 0 — без запаса; так же `ExplicitLineFit.Scale/Fits`); `\q2` во всех событиях текста хука и
  темы (`stillEvents`, select — через `selectHook.look` `noWrap` в explicit-пути,
  typewriter — как был). `subtitles.FitExplicitLine` (`ExplicitLineFit`: ширина в полный размер, место 90 %, наименьший
  масштаб `hookMinScale` 50 %; у typewriter — с двумя курсорами, как `cursorWords`) → `reel.WidthErrors` (`fit.go`): строка шире места даже при наименьшем масштабе —
  `*FieldError` на `opening.hook.lines[i]`/`titles[i].text` (только `kind: topic`); `reel validate` — ошибка (код 1),
  `reel render` — warn с числами (`Validate` их не содержит: старые cut.json рендерятся). Субтитр у края хука:
  `reel.UnderHookMinOverlap` 0,25 с — общая для `underHook` (timeline `under_hook`) и render (`ExplicitData.MinOverlap`:
  `subtitlesWith`/`shownWith` — хук и тема не ужимаются под такой субтитр, он на обычном месте; обычные заголовки — по
  любому пересечению, как раньше); measure берёт `under_hook` из timeline. Чтобы такой субтитр на обычном месте не
  рисовался поверх хука или темы (до ~7 кадров), `reel.clearTexts` (`clearOf`) кончает текст хука с строками и темы на
  старте субтитра (или начинает на его конце): `timeline.hook.reel_end` и `titles[].reel_end` — фактические, fade в
  `stillEvents`/select ужимается сам, зум хука (`hookZoomOf`) и рамка select — по исходному времени хука. Тизер: `opening.teaser` — тип `Teaser`
  (`from`, `to`, `zoom` 1,0–1,6, пусто = `DefaultTeaserZoom` 1,0; `Span()`), зум — у части тизера в `framingSpans`
  (интерфейс камеры — ASS поверх, не масштабируется); паузы тизера — `roughcut.SpanData.TightPauses` (`cutGrid.tight`):
  пауза считается от громкой речи до громкой (`loudEdge` в `pause`, края тишины в `silenceCut`), тихие окончания — её
  часть, но остаются в рилс; оставляется max(`breathPause`, окончания + tailMin + leadMin). Основная часть — как была
  (тизер и основная часть и раньше сжимались одинаково; вероятная причина паузы 0,4 с в тизере — тишина ≤ 0,3 с без
  тихих окончаний по краям, она не сжималась; стык `pause` в тизере — сжатая пауза внутри одного куска, не граница). `reel.Warnings`
  — тизер длиннее `MaxTeaserDuration` 3,5 с по словам: `warning: …` в выводе `reel validate`, не ошибка.
  `measure.json`: `teaser_duration` (конец последней части тизера, 0 — нет), `suspect_words`. Подозрительные слова
  (`suspect.go`): `MarkSuspects` — `Word.Bursts` (вспышки речи над порогом reel, `roughcut.HeardSpeech` без щелчков и
  без отрезков у края слова короче `suspectEdge` 0,1 с — хвост или начало соседнего слова, `withoutEdgeRuns`;
  разделённые ≥ `SuspectGap` 80 мс окон не громче `ending`; только при ≥ 2) и `Word.Suspect` (bursts или длина
  **звука** — от первого до последнего окна речи внутри слова, `wordBursts` → `(bursts, sound)`; без контраста — по
  Whisper — > `SuspectStretch` 2 × `ExpectedWordDuration` = 0,15 + 0,07 с на букву/цифру); долгая гласная без тишины —
  одна вспышка, suspect только по длине; слово, растянутое Whisper в тишину, по длине звука не suspect.
  `suspect_words[].duration` — по Whisper. `reel transcribe`
  размечает новый transcript.json и дописывает метки в старый без `-force` (`Preparer.remark`, если все три файла есть и
  метки изменились; иначе `ErrTranscriptExists`; id не меняются); measure считает `suspect_words` сам по
  transcript.json + levels.json исходника (`SuspectWords`, каждое вхождение в рилс). Проверка —
  `subtitles.TestExplicitTwoLineTopic` (19 + 18 заглавных → 2 строки, ≤ 90 %, 80–85 %: 82 %), `TestExplicitHookNoWrap`,
  `TestFitExplicitLine`, `TestExplicitMinOverlap`, `TestExplicitHookEndsAtSubtitle`, с ffmpeg — `TestHookWidthWithFFmpeg` (ширина персиковых пикселей
  каждой строки = оценка ± 3 %, третьей строки нет); `reel.TestUnderHook`, `TestWidthErrors`, `TestWarnings`,
  `TestTeaserZoom`, `TestClearTexts`, `TestMarkSuspects`, `TestWordBursts`, `TestSuspectWordsOfTheReel`, `TestPrepareMarksSuspects`,
  `roughcut.TestCutSpanTightPauses`; `cmd/reel` `TestRunValidate`.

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
