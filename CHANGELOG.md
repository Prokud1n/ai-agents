# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- `reel` render and measurements by the live run of 04.12 (W2.3): `opening.teaser.zoom` (1.0–1.6, empty — 1.0) zooms
  the teaser (the camera interface over it is not zoomed). `reel validate` rejects a line of the hook or the topic that
  is wider than the frame even at the smallest scale (`opening.hook.lines[i]`, `titles[i].text`: break it into more
  lines; `reel render` only warns) and warns (`warning: …`, not an error) about a teaser longer than 3.5 s by its
  words. Suspect words: `transcript.json` marks a word with `"bursts": N` (2 or more bursts of speech inside it apart
  by a silence of 80 ms or more — Whisper merged a repeat; a run of the next word at its edge does not count) and
  `"suspect": true` (that, or its sound more than twice as long as its letters say — by the levels, not by Whisper's
  time, which stretches short words into the silence); `reel transcribe` adds the marks to an existing `transcript.json` without `-force` (the ids
  stay). `measure.json` gets `teaser_duration` and `suspect_words`
  (`[{"id", "reel_start", "reel_end", "bursts", "duration"}]`).

- Editor workflow hook (W2.1): the hook is the first 2–3 s of the reel and only has to catch the viewer — a teaser,
  a coloured hook text with the subtitles under it, or her phrase with subtitles alone (`opening.hook.lines: []`);
  the topic of the reel comes after it (`titles[].kind: topic` and/or her phrase). The trainer sets the hook herself:
  `/reel <video> [caption] [хук: <text>]` and `хук:` in a `/reel-fix` edit write a `# Хук от тренера` section to
  `requests.md` (the latest one counts); the editor follows it word for word and notes «Хук: set → done» in
  `brief.md`. Subtitles are always there while she speaks (under the hook too), unless a coloured text repeats her
  words; whole phrases by default. New findings of the critic: C7 — the trainer's hook is not in the reel, C8 —
  speech without subtitles, H8 — text hard to read in the frames; H2 now asks whether the hook catches (a hook off the
  topic is fine), M4 — no topic after the hook.
- `reel` hook and readability (W2.2): `opening.hook.lines` may be empty — the hook is the speech with its subtitles
  (`animation: none`, no speed lines), the zoom and the time of the hook stay; a new title `kind: topic` (at most one,
  the first of the titles, up to 3 lines) is drawn as large as the hook with its shadow, still, the subtitles under it.
  The subtitles under the hook are shown at their time under its lines (`under_hook: below`), the hook moved up and made
  smaller when it and two lines of subtitles do not fit the top 38 % of the frame (a hook or a topic alone stays there
  too, over the face); a topic may start on a word under the hook — shown from the end of the hook, at least 1.5 s. The hook of `reel render` is 25 %
  larger (its lines up to 90 % of the width, the width of Fira measured as libass draws it) with a dark soft shadow; the
  speed lines stay off the face. The colour of the frame is fitted to the luma of the source (`source.json`) as the
  product's grade does: a light wall over a darker bottom comes out with the top about 16 levels darker than the bottom
  (the trainer's 78 / 124 / 94), the pieces shown closer get a shadow of their own by the zoom window (as the product's
  T3.30), the line «Цвет кадра» with the share of the zoom goes to the render log.
- Animations of `reel render` (W1.5): the `typewriter` hook is typed letter by letter with the cursor «|» (all of it in
  min(1.2 s, 60 % of the hook), the letters never move, then the cursor blinks until the hook goes); `speed_lines: true`
  draws white comic speed lines from the edges of the frame over the first second of the hook, clear of the hook and
  fading out; the teaser gets the interface of a camera (● REC with the time code running from 0, «4K 30», a battery,
  the corners of the frame, the autofocus frame and «ISO 200 1/60 F1.8»); with `subtitle_reveal: words` a subtitle is
  shown at once translucent and every word becomes opaque when its sound starts (a text whose words do not match the
  words of the subtitle is revealed evenly, with a warning). A subtitle with less than 0.5 s left after the hook is not
  shown (`under_hook: hidden`); the warnings about the top line come in a fixed order.
- Editor workflow measurements (W1.3): `reel measure -dir VDIR` writes `measure.json` — the loudness of the reel
  (integrated, true peak, LRA), pauses over 0.25 s inside the speech, the sound level ±30 ms around every joint with
  speech at the cut, the lag of every subtitle and title against the sound of its first word, how long a subtitle is
  shown and the luma of the picture; the threshold of speech is the one of the source shifted by the gain of the render.
  `reel retranscribe -dir VDIR` transcribes the reel again and compares it with the intended words (`match`, missing,
  extra and changed words with the nearest joint; numbers are compared as digits). `reel frames -dir DIR [-at …]`
  makes contact sheets with captions, at most 12 frames a sheet (more on `<kind>-2.png` …): the joints (the frame
  before and the frame after each), the texts, every 4 s and the extra moments of a round in `frames/`, or the
  moments of the source in `DIR/look/` when the directory has no timeline. `measure.json` tells where the threshold
  of speech came from and whether each lag was found by the sound or by Whisper; a breath between words does not
  break a pause.
- `reel render -cut CUT -out VDIR` (W1.2): the reel exactly as `cut.json` says — the teaser (black and white) and the
  segments in the order of the reel (a reordered segment too; neighbours in the source are cut as one speech), the
  edges of every piece and its pauses (longer than 0.3 s heard, compressed to a breath) placed by the sound level as the
  rough cut places them, the zoom of every piece and of the hook (its end moved to a joint within 0.3 s), a neutral
  colour (warmth only), −15 LUFS with the true peak under −1 dBTP; the subtitles and headings from the sound of their
  first word (a subtitle under the hook starts at its end or is not shown: `under_hook` in timeline.json), headings
  above or below the subtitles clear of the top line and of them, the hook (the select animation; typewriter and the
  speed lines come in W1.5) and the top line in the trainer's style, the texts as written. Writes `reel.mp4` and `timeline.json`
  (the parts, joints, words, subtitles, titles, hook and the measured loudness); an invalid cut is listed as by
  `validate` (exit code 1).
- Editor workflow prototype on Claude Code agents (W1.4): `/reel <video> [caption]` and `/reel-fix <slug> <revision>`
  (`.claude/commands/`) run up to 3 (fix: 2) rounds of the `reel-editor` subagent (writes `vN/brief.md` and
  `vN/cut.json`, validates it with `reel validate`), `reel render`, `reel measure`/`retranscribe`/`frames` and the
  independent `reel-critic` subagent (reads the measurements and frames but not the editor's brief, writes
  `vN/review.md` with APPROVED or CHANGES); `edits/<slug>/report.md` names the best version and the rounds. The
  trainer's style, the critic's rubric and the `cut.json` format for the agents are in `workflow/editor/`.
- Editor workflow tools (W1.0): `cmd/reel` (`make reel ARGS="…"`), one binary with the commands `transcribe`,
  `validate`, `render`, `measure`, `retranscribe`, `frames` (the last four answer «not implemented yet» until W1.2/W1.3).
  `reel transcribe -in SRC -out DIR` writes `transcript.json` (the Whisper transcript with the loudness of the source,
  every word with a stable id `w<index>` and its segment), `levels.json` (the sound level in 10 ms windows with the
  noise floor, the loud speech and the threshold of speech of the rough cut) and `source.json` (ffprobe and the
  brightness of the picture). `reel validate -cut CUT [-dir DIR]` checks the decision of the editor agent
  (`cut.json`) against the transcript and lists all the errors with their fields (exit code 1) or prints a summary;
  the hook ends on the word `opening.hook.until` (2.0–3.5 s), titles go after it. An existing `transcript.json` is
  kept unless `-force` (only the missing levels.json/source.json are made) (the word ids are shared by all the rounds). Exit codes: 1 invalid cut, 2 command line, 3 failure.
  The contracts of all the files of a run are the types of `internal/reel`; the product editor is unchanged.
- Selection reliability (T3.29): a screen note whose start the editor cut is moved onto the first kept word after it
  when the media worker would show it there anyway; otherwise the check tells the model which note («раздел «ошибка
  2»»), on which word and time it stands, which words around it are cut (and by which field), the nearest kept word and
  what to do (after the other checks, so the model sees them first). When the last attempt fails only by such notes,
  the selection is accepted: a section is put on the first kept word after it (the question of its point), the other
  notes are left out («Плашку «…» не поставил: место, где она начиналась, не вошло в ролик. Если она нужна — напишите
  в правке, к какой фразе её поставить.», a line in `decisions.log`) instead of the automatic cut of the whole source.
  The hints (the cut end of a sentence, the ending) are given on the last attempt too (they never take one; the calls
  of submit_edit are bounded); when the correction after a hint fails the last attempt, the decision the hint was
  given on stands. New hints, once each: a selection or a revision for the length that keeps
  the announced number of points («три правила») but cuts some of the numbered points («первое / второе / и
  третье»), and a revision that leaves a word or two of a sentence it cut. The corrected subtitle words are one line
  right after the hook and the screen notes («Исправил в субтитрах: «…» → «…», …»), never folded into «И ещё
  изменений». The editor's prompt: keep all the numbered points of an announced number or cut the announcement too,
  cut a sentence to its last word, put a section read twice on the last reading.
- Light with the zoom and clean joints (T3.30). The brightness of the source is measured in the window of the 1.3×
  zoom too (the same key frames, the same pass), and the zoomed pieces get a shadow of the top of their own: under the
  shadow of the frame their thirds came out equal (88 / 88, almost half of the reel zoomed: −6 over the reel against
  −10). Now the plain pieces, the zoomed ones and the whole reel are estimated 13 darker at the top than at the bottom,
  the mean of the reel at about 99 (a zoomed piece may be darker when the plain ones keep the reel at 96, but never
  more than 6 darker than a plain one: the light does not jump at a joint; the line then says so).
  The «Цвет кадра» line shows the share of the zoom, the estimates with and without it and the shadow of the zoomed
  pieces. At a joint around removed words the cut stops where their sound starts and starts where it ends, not where
  the speech recognition says: no cut-off start of the next phrase at the end of a piece and no tail of a removed word
  at the start of the next one (also at the start and the end of the reel).
- The editor runs on Opus (T3.32, `model: claude-opus-5-5` in `agents/editor/agent.md`; the other agents stay on
  `LLM_DEFAULT_MODEL`): its price is already in `LLM_PRICES` of `.env.dist`, so its cost is recorded.
- Light by the frame (T3.28): the brightness of the source is measured with its upper and lower thirds (the same key
  frames, the same pass), and the shadow of the top is fitted to them — a light wall over dark clothes gets a stronger
  shadow (up to 70 %) and a weaker exposure curve, so the upper third of the reel is darker than the lower third (the
  estimate aims at 13 code values; the trainer's 78.5 / 93.5) and the mean stays at about 99; the bottom is never darker
  than before. `MEDIA_WORKER_GRADE_TOP` is now the least shadow (0 — none). The warmth is ±2 instead of ±3 (warmer than
  the trainer's). The shadow never takes the estimated mean of the reel under 96 (the line says «тень на пределе по
  средней»); a source wider than 9:16 padded to the frame (the rotation of a phone video counted) keeps the configured
  shadow. The «Цвет кадра» line of `decisions.log` shows the thirds of the source and the estimated reel.
- The trainer's subtitles keep the sentences apart (T3.27): the end of a sentence is never shown with the start of the
  next one; a short sentence of its own («второе», «и третье») stands alone, or, said quicker than 0.6 s
  (`layout.phrases.min_duration_short`), goes with the whole next sentence, an ordinal with the first piece of a long
  one («второе: они …»); a chain of one-word sentences the speech recognition ends with periods («подскажу. поправлю.
  поддержу.») is one subtitle with commas; the end of a recognized segment is a sentence end unless the next one goes
  on with a small letter. Orthography: «онлайн-тренировка» also across a pause or such a segment end (a slow question
  under a heading), «тренажёр» and «четвёртый» in all their forms, «офлайн» for «оффлайн», «?» after a clear question
  («а что если…», «а вдруг…», «а если…», «почему…», «можно ли…»; not «вряд ли», «то ли», «разве что», «сколько себя
  помню, …», «так что если…», a comma unless the last clause asks), after the first sentence of a section with «а
  если» also with a comma unless the last clause answers («…, делайте мягче»); the hook, the screen notes, the headings and the exercise titles get the hyphens, «ё» and spellings
  too (a word in capitals stays in capitals). The question under a section heading appears 0.2 s after the joint of
  the cut it starts at (the heading stands on the late start of the recognized word), not before the heading, at most
  0.3 s after the voice (`section.lead` was 0.35 s after the heading). The trainer's hook takes two lines made smaller
  (down to 50 %) rather than three: a hook of up to about 75 characters no longer reaches the face.
- Selection and joints (T3.26): the cleaning keeps the end of a kept sentence — when cleanup_words cut the last words
  of a sentence whose start stays (the end of the climax), the editor is asked once to bring them back (the same
  decision again is accepted), a link or reaction said as a line of its own and a failed take at the end of a sentence
  are still cut; the failed takes the cleaning cuts (the earlier of two takes said within 20 s while the later stays,
  one copy of words said twice in a row) no longer count against its floor, so a short video is not left with a
  broken take; a joint where the speech recognition stretched a word over the room noise or a breath is cut by the
  sound, so no long silence is heard there (a quiet stretch of more than 0.15 s after the last speech of a word is
  not its ending; at a pause 0.15 s of it stays, a word said quietly all through is kept).
- The picture of a talking head as in the trainer's own reels (T3.25): darker and slightly warmer, the top of the frame
  (the light wall under the subtitles) in a soft shadow, so the white subtitles read; a source that is already dark is
  darkened less or not at all (its brightness is measured on a few key frames). `MEDIA_WORKER_GRADE`,
  `MEDIA_WORKER_GRADE_EXPOSURE` (−0.3 EV), `MEDIA_WORKER_GRADE_TOP` (30 %); not in a workout.
- The trainer's subtitles are whole phrases, as in her reels (T3.23): a subtitle ends at the end of a sentence or at a
  pause of 0.25 s (not right after «и», «в», «не»), a phrase too long for two lines of 30 characters is split at a comma
  or before a conjunction into pieces of at least four words, a piece of fewer than three words or shorter than 1.5 s
  is glued to its neighbor (or the cut between them is moved) and otherwise stays until the next subtitle; lines are
  cut by sense, not after a preposition, a conjunction or «не». The speech recognition's misses are fixed in the
  subtitles: «кто-то», «что-нибудь», «онлайн-тренировки», «онлайн-тренер», «из-за», «во-первых», «всё равно», «ещё», a
  capital in the middle of a sentence. A subtitle after a pause fades in over 0.2 s. The hook takes two lines made
  smaller rather than three, a phrase that repeats the hook right after it is not shown, the question under a
  section heading is shown with its speech but not before 0.35 s after the heading (also when the editor cut the
  reading out of the sound and the heading starts on the question), the heading stays to the end of the question, and «и страх номер три» or «Страх. Номер три.» are
  hidden whole under «СТРАХ 3». New style fields: `layout.phrases`, `layout.orthography`, `layout.fade_in`,
  `hook.fit_scale`, `hook.hide_repeat`, `section.lead` (off in `style-phrase.yaml` and `style-words.yaml`).
- The editor selects a long talking head like the trainer (T3.22): heading → points → the proof or story of the last
  point (the climax, never cut for the length) → the question to the viewer and the call → the next part; the
  self-introduction and «подписывайся» after the call are cut unless the trainer asks to keep them; short links and
  reactions between phrases («не переживай», «ну что», a swear word as a reply) go with the cleaning; the spoken section
  heading («ошибка номер два») is cut from the sound (remove_words, not the cleaning) and the section plate stands where the speech goes on; names
  distorted by the recognition are corrected in the subtitles. A selection that cuts the end of the last
  section and keeps the introduction after the call gets one hint back (the same decision again is accepted) and a line
  in the decisions log.

- The trainer's own style is the default subtitle style (T3.20), measured on the reel she edited herself: the speech in
  phrases of one or two lines, small white Manrope Regular, the first word of a sentence in small letters, no accents,
  plates or vignette; the hook in large peach Fira Sans Extra Condensed ExtraBold capitals that appears as an object
  selected in an editor (a thin frame with handles and a cursor, growing from the right to its place in half a second)
  and stays until the first section; section headings («СТРАХ 1») above the subtitles, one at a time; the top line
  `REELS_TOPBAR_LEFT` / `REELS_TOPBAR_RIGHT` («tg: @ana_prokudina … 2x») over the whole reel. The style of the reference
  reels is `assets/subtitles/style-words.yaml` (`/app/subtitles-style-words.yaml`), the phrase style stays
  `style-phrase.yaml`. New style fields: `hook.margin`, `margin_side`, `max_lines`, `until`, `animation`, `section`,
  `topbar`, `handle.enabled`, `layout.lowercase_sentences`.
- Section headings of a talking head: `section` in `screen_notes` (up to 24 characters), proposed by the editor's model
  where the trainer goes to the next point; «На экране: 3 раздела.» in the description.
- Obscene words in the subtitles, the hook, the notes and the exercise titles are shown with one letter masked
  («х*йня», «б*ять», «долбо*б»; «Ебола», «ебонит» stay); the sound is not touched.
- In the trainer's style the speech is not shown under the hook (`hook.hide_subtitles`; a phrase started under it is
  shown from its end), only the words that read a section heading out («страх номер один») are not shown under the
  heading — the rest of the phrase (the question) is, and a phrase at the heading that does not read it stays, the
  heading stays to the end of the question after it (2.5–6 s), a callout replaces a heading. The hook is measured by
  the advances of its font (122 px, the frame 16 px around the text), stands small for 0.95 s (35 %, 30 px lower),
  grows to the left with its right edge held in 0.28 s slowing down, the cursor goes at 1.67 s, and stays 1.8–2.5 s.
  The first word of a sentence is lowered unless it has more capitals (МФЦ, PDF); a name at the start of a sentence is
  lowered too (Whisper does not tell it apart) — accepted.
- The editorial selection of a long first version (longer than the target, 66 s by default) cuts the failed takes
  through `cleanup_words` too: they count in the length of the reel and get the line about the cleaning in the
  description, without the floor of a cleaning; a revision and a workout still refuse them.
- A style file names its base: `base: trainer | words | phrase`; a file without it starts from the phrase style, so the
  files written before keep their look (the full `style.yaml` of T3.17 gives the reference reels' style). The app warns
  at the start when `REELS_HANDLE` is set but the media worker draws the trainer's style, which has no handle.

- The editor cleans the first version of a talking head (T3.19a, `EDITOR_CLEANUP`, default `true`: every first
  version waits for the model): the model removes the failed takes (the same thought said again 5–90 s later: the
  last full take stays), a phrase said again in a row («ну привет» ×3 → one) and the preparation for the shooting (a
  countdown, «начинаем», «это последний дубль», talking to the operator) through `cleanup_words` — with a caption
  too, the caption's own cuts are described as before (`editplan.Request.Cleaning`). Without a caption
  (`CleanupOnly`) the trim and `remove_words` count as the cleaning; no length, cuts by time, exercise titles or
  muting; the workout mode without cuts; a cleaning that keeps less than a quarter of the reel or less than 15 s (a guard against «cut almost
  everything» only, not a limit of the cleaning) goes back to the model, a second failure renders the automatic cut with a note and the hook if it passed its checks.
  With `EDITOR_CLEANUP=false` the hook-only first version works as before. The prompt lists the hints found by the
  code: similar kept phrases (stems without stop words; a different numeral or a series of three is not a repeat; the
  12 most similar), words said again in a row inside a phrase, phrases about the shooting. The draft says «Убрал
  неудачные дубли и подготовку к съёмке: N фрагментов (M с).» in one line, the decisions log names every range. The
  selection drops the failed takes first.
- `declined` in `submit_edit` (T3.19a): requests the editor does not do — music, color, effects and transitions,
  B-roll, speed, beauty filters, reordering — are marked by kind and the trainer gets a prepared text for each
  («Музыку добавьте в Instagram при публикации — я её не накладываю.»): with the rest of a caption or a revision, with
  a request not understood, or as the refusal; the model's own words are never shown. The head of a draft's
  description is cut to the caption limit too.
- Leases of local edits (T3.19c). A job of `make edit` carries the lease token of its run (`editjob.Job.Lease`,
  `omitempty`); the run holds the key `<stream>:lease:<job>` with a 20 s TTL and refreshes it every 5 s while it waits
  (`editlocal.LeaseBoard`, `Runner.holdLease`). The worker treats a leased job whose key is gone or holds another token
  (the job on the board) as abandoned: it is not run or is cancelled, and a temporary failure is stored (atomic
  `Board.Finish`), so a killed run (`docker kill`) no longer leaves the worker rendering for minutes for nobody (up to
  25 s), and a live run that slept past the TTL retries at once (a render via `Retry`, without the model). A refresh
  never takes over another run's lease (`Board.RenewLease`, Lua: own key or none); a run whose lease another run took
  stops with «эту версию монтирует другой запуск make edit: дождитесь его». The next run of the same version takes the
  job of the killed run off the board first, unless it is done for the same caption or revision. Jobs of the app have
  no lease and behave as before.

- Screen notes of a talking head (T3.17). The editor's model puts what the trainer lists or names on the screen
  (`screen_notes` of `submit_edit`: a list title «3 вещи», list items «1/ на русском», callouts «6 лет»; at most 12, 40
  characters, from the speech only, no markup, emoji or hashtags; a start by a word or seconds of the source, an
  optional end; the whole list per version, an empty one removes it; talk mode only, allowed in a reel stopped only for
  the hook). They add up over the versions (`roughcut.Edit.ScreenNotes`), go onto the reel's timeline with the cut
  (`roughcut.RemapScreenNotes`: a note that starts in a cut piece is dropped) and are drawn in the hook style at its
  place once the hook is gone: the items pile up under the title line by line until the list ends (its end, the next
  note that is not its item, or 5 s after its last item), at most 4 lines (the earliest items scroll away), a callout
  alone for 1.5–3 s; in the phrase layout the subtitles shown with a block stand under it over the extended shade. The
  revisions «убери пункты», «поменяй пункт 2 на …», «добавь выноску … на …» make a new version without the speech
  recognition. The draft says «На экране: 3 пункта и 2 выноски.» or «Убрал пункты и цифры с экрана.», `decisions.log`
  lists them; the refusal texts name the new skill.
- The trainer's handle and the end card (T3.17): `REELS_HANDLE` (app; empty by default, `.env.dist` shows
  `@prokudina.ana` in a comment; strictly `@` and 1–30 of `a-z0-9._` — `editjob.CheckHandle`, checked at the start of
  the app and again by the worker, which gets it in the job, `editjob.Job.Branding`), `REELS_HANDLE_ICON` (true),
  `REELS_END_CARD` (true). The handle is drawn small in opaque white Manrope Medium 32 px with a 2.5 px shadow of 75 %
  black at the right edge on the row of the words over the whole reel (`handle.y` 0: placed by the layout), with a
  simple Instagram icon drawn as ASS vectors (rings of a rounded square and a circle, and a dot) with the same shadow;
  over the last 2 seconds (at most a third of the reel, with at least 2 s before them) the frame darkens (70 % black,
  500 ms fade) and the icon and the handle stand large in the middle; the words and the screen notes end where the card
  starts — the reel is not longer, the sound is untouched. In talking heads and workouts. Sections `handle` and
  `end_card` of `style.yaml`.
- `TestBurnReferenceStyleWithFFmpeg` (in the media image too): the word on its white plate, a callout, the handle and
  the end card checked by pixels; `TestIntegrationScreenNotes`: the hook, two items and a callout, then «убери пункты»
  without the speech recognition; `TestRenderSpeed` logs what the reference style costs against the phrase style.

- `make edit` — the editor without Telegram (T3.18). `make edit FILE=<video> [CAPTION=…] [OUT=./edits/<name>]` runs
  the app's edit of a local video — the editor's model, its decisions, the running media worker — and puts the reel,
  `plan.json`, `decisions.log`, the draft's description and the timings by stage into `OUT/v1/`; `make edit OUT=…
  REVISION="…"` makes the next version as a reply to the draft would. Nothing goes to the group and no task is queued:
  the task is synthetic (ID above 10^18 from a Redis counter), the state is `OUT/state.json`. The summary shows the
  model's calls and their cost for the run (also recorded in `llm_usage`). New binary `cmd/edit-local` in the app image,
  `scripts/edit.sh` (the video is mounted read-only, `OUT` belongs to the user). Ctrl+C takes the job off the worker's
  board; `OUT/.lock` keeps two runs out of one directory (the lock of a killed container is removed by `make edit`); a version made but not downloaded is `pending` in
  `state.json` and `make edit OUT=…` alone downloads it; the source gets a random S3 name and a taken key is never
  overwritten; `~` in paths is expanded, `$` in texts is kept; an app image older than the code asks for `make up`
  (the check is shared with `make kb-*`, `scripts/image-age.sh`).
- Hook title of a reel (T3.15b). The editor's model proposes a hook (`hook_title` of `submit_edit`: an address to the
  audience or a personal fact or thesis from the speech, 1–14 words, at most 90 characters, quotes around it and a
  period at the end dropped, in the language of the reel, no promises the reel does not keep, no emoji, hashtags or
  markup; checked by `editplan`) for every first version, talking head or workout, so with `EDITOR_HOOK_TITLE=true`
  (the default) every auto job stops after the plan (`editjob.Job.Hook`) — one more model call for a short reel that
  had nothing else to decide (~0.03 USD without the prompt cache, ~0.007 USD with it); such a reel is not cut by the
  model (`Request.HookOnly`: `Apply` refuses cuts and trims), and the draft of a first version the model left without a
  hook says how to add one; `false` keeps the old flow. Without the model the reel is rendered without a hook (on
  429/5xx after the task's retries). The media worker draws it with libass in the new `hook` style of `style.yaml`
  (Manrope Regular 60 px — `assets/fonts/Manrope-Regular.ttf`, cut from the same variable font as Manrope Medium —
  plain white with the soft shadow of the subtitles, centered, at most 4 lines wrapped by words, 150 ms fade; a key
  word in color and a plate under the lines are options, off by default) at the subtitles' margin from the start until
  half a second after the first phrase, clamped to `min_duration` 2.5 s .. `max_duration` 8 s and never past the reel.
  The subtitles of that time stand right under it (`MarginV` of their events, by the hook's actual number of lines)
  over an ASS drawing that extends the vignette under the hook and them until the last of them ends (the ffmpeg graph is
  unchanged); the subtitles also drop control and invisible characters of the hook and cut it to 90 characters by
  words. A custom `SUBTITLES_STYLE_FILE` without a `hook` section gets the defaults. The style validation keeps a hook
  of 4 lines and the shifted subtitles clear of each other, the exercise titles and the Instagram zones. The trainer
  changes, adds or removes it by a revision («поменяй заголовок на …», «убери заголовок»): a new version is rendered
  from the stored transcript, and the hook adds up over the versions (`roughcut.Edit.Hook`). The draft says
  «Заголовок: «…».» or «Убрал заголовок.», `decisions.log` names it, `cmd/subtitles` has `-hook`.

- Sound and dynamics of the editor's drafts (T3.15a). The draft is brought to -14 LUFS integrated, whatever the phone
  recorded: the loudness of the source is measured (`ebur128`) in the same ffmpeg pass that extracts the audio for the
  speech recognition and stored in the source transcript (`loudness`); the render and every revision give the sound
  one gain (`volume`, the target minus the measurement) and a peak limiter (`alimiter` at -2.0 dBTP, 5 ms lookahead
  compensated, 50 ms release), so the dynamics of speech stay as recorded and the true peak after AAC is at most
  -1.5 dBTP. A transcript stored before has no measurement and is normalized by `loudnorm` in one pass. A source
  quieter than -50 LUFS (silence, noise) and a muted reel are not raised. A talking head gets a light noise reduction
  of speech first (`highpass` 80 Hz + `afftdn` nr 10 dB, its noise floor 36 dB under the loudness of the recording,
  within -80…-35 dBFS, -50 without a measurement; the 25 ms delay of `afftdn` is compensated, the sound stays in sync
  with the picture); a workout does not (it would eat into the music). A talking head also gets the jump-cut zoom: at
  the joints the framing alternates between the plain frame and one 9 % closer (static, the fixed point at the middle
  across and 40 % down — the face), a piece shorter than 1.2 s keeps the framing; the 1080×1920 frame is zoomed after
  the fit and the tone mapping, under the shade and the subtitles, and in `pad` mode the black bars stay black.
  `decisions.log` ends with «Звук и кадр»: the loudness before → after and how (the gain in dB or `loudnorm` without a
  measurement), the floor of the noise reduction and the number of zooms. New `MEDIA_WORKER_LOUDNESS` (`-14`, `off`),
  `MEDIA_WORKER_DENOISE` (`true`), `MEDIA_WORKER_ZOOM` (`9` %, `0` off). Render speed (`TestRenderSpeed`, 4K60 HEVC
  HLG, 2 CPUs, the talk rendered with and without them on the same runner, 2a1e23a): 3.05 → 3.10 s of render per
  second of the reel, +1.4 % (an earlier run +3.1 %: 3.39 → 3.50); the workout 2.46 s (main: 2.85 on another runner). The synthetic bench does not cover
  the expensive path: its sound is measured (the cheap gain and limiter, not the one-pass `loudnorm` at 192 kHz of an
  old transcript; the zoom costs the same whatever the number of zoomed pieces).
- Editorial cut of a talking head (T3.16a). A first version longer than `EDITOR_REELS_TARGET_DURATION` (60 s) by more
  than `roughcut.TargetMargin` (10 %: over 66 s) after the cleaning is planned by the worker and given to the editor's
  model even without a caption or disputed repeats (shorter ones are rendered at once, no model call; the worker and
  the app decide by the same `roughcut.LongerThanTarget`): the model keeps the best phrases — a hook in the first seconds, one
  thought in finished sentences, the closing thought or call to action — so the reel is 30–60 s, cutting whole
  phrases with `remove_words`/trim (no reordering, no render changes). A length in the caption or a revision («сделай
  40 секунд», «оставь минуту»; «до 30 секунд» as 0.85 of it, «не сокращай» as the current length) goes to the new
  `target_seconds` of `submit_edit`; `Apply` checks the
  reel within ±15 % of it (or of the recommended range), otherwise the model gets the reason once more. The draft of a reel that got shorter says
  «сократил под рилс», how the reel starts and ends and what did not make it; `decisions.log` has the reason and, as
  details not counted among the decisions (`roughcut.Edit.Details`), the length and every phrase left out.
  `fix_words` takes the word as the model reads it at the index and refuses a wrong index. Without a decision the cleaned cut is rendered with a note that the reel is longer
  than recommended. The selection rules are a section of `agents/editor/agent.md`, with a section for the trainer's own
  style to be filled from her best reels.
- Onboarding in the chat (T4.3a). `/help` and `/start` explain what each role does, where to send what, the commands,
  examples of revisions for the editor and how to give feedback; in a topic the part about that topic comes first. On
  start the gateway sets the command menu of the group for the marketer's bot (`setMyCommands`: `/help`, `/idea`,
  `/ideas`, `/idea_done`, `/idea_drop`, `/feedback`, `/status`) and removes the menus of the other three bots, so the
  commands are listed once; a failure is only logged. The service command `/onboard` (`TELEGRAM_ADMIN_USER_IDS`, empty —
  anyone of the allowlist; an admin outside the allowlist is warned about in the log) publishes short greetings in
  «Планёрка» (from the marketer), «Исходники» and «Продакшн» (from the editor) and pins them with the marketer's bot; a
  repeated `/onboard` edits them without a new pin instead of posting duplicates (`onboarding_messages` keeps the
  message, its topic and whether it is pinned); without the right to pin the admin gets an honest answer and
  «Техничка» a note.
- Pilot feedback and metrics (T4.5, `internal/pilot`, migration 008). `/feedback <text>` in any topic is saved
  (`feedback`: author, text up to 2000 characters with a note when cut, topic, and the task and version when it replies
  to a draft), copied to «Техничка» with a link and thanked with «Спасибо, передал команде.»; an empty one gets a
  hint, a forwarded one is refused, a redelivered one is saved and copied once and thanked again. The metrics are
  counted from `tasks`, `task_versions` and `task_feedback` (tasks created in the period, by agent; the `/idea` cards
  apart from the marketer's other tasks): created, approved, approved without revisions (share), average revisions
  asked before the approval, rejected, failed, and for the editor the time from the task to the first draft (median
  and maximum), plus the number of feedbacks. `/status` adds them for 7 days; a weekly report with the week's feedback
  goes to «Техничка» as one message (feedback that does not fit is counted) at `PILOT_REPORT_WEEKDAY` /
  `PILOT_REPORT_TIME` (`TEAM_TIMEZONE`, empty — off), at most once a week (`pilot_reports`), a missed one is sent on
  start within a day.

- Idea backlog (T2.4, `internal/ideas`, migration 007). `/idea <text>` makes an idea card instead of a brief: the
  marketer answers with the final `submit_idea` tool (title, what the reel is about in 1–3 sentences, format — talk,
  workout, carousel or other with a note — and the hook); the card is checked (lengths, known format, no control or
  invisible characters; an invalid card goes back to the model once) and kept by fields per version (`idea_cards`), the
  draft text is made from the fields. «Одобрить» under a card is «В бэклог»: the approved card becomes an idea with a
  short number (`ideas`, one per task: a repeated press or a redelivery makes no duplicate), the marketer answers «Идея №N
  в бэклоге…» instead of «Одобрено.»; a revision by a reply makes a new card version, a rejection saves nothing
  («Отклонено: в бэклог идея не попала.»). New commands of the marketer, answered at once without a task or the model:
  `/ideas` (new ideas, the newest first, 15 lines and «…и ещё N»), `/idea_done N` and `/idea_drop N` (honest answers to
  an unknown number or an idea closed before). Statuses `new` → `planned` → `done` / `dropped`; for `/plan` (T2.2) the
  service has `ListForPlan` and `MarkPlanned`. An approved idea whose save failed is restored by the next list. Ideas in
  plain messages without `/idea` are not recognized on purpose. A card keeps its draft text (`idea_cards.content`): an
  idea is made only of the card that is the approved draft in `task_versions`, and a stored version's card is not
  replaced by a stale run. A forwarded `/idea` is marked as someone else's words in the prompt and flagged in `ideas.forwarded` (the mark is not
  kept in `source_text`); forwarded `/idea_done`
  and `/idea_drop` are not run. A revision of an idea made before the backlog fails at once with a clear text; a card
  the model could not revise gets its own text. Dates for the trainer are in `TEAM_TIMEZONE` (default
  `Europe/Moscow`; the time zone database is built in).
- Workout editing (T3.10). A cut has a mode, kept in `plan.json` (`Edit.Mode`, `Plan.Mode`) and carried over the
  versions: `talk` (as before: pauses, fillers and failed takes are cut) or `workout` — the video stays whole, only what
  the editor cut explicitly goes (words, `Edit.CutTime` fragments by time, trims by time, accepted repeats). The model
  chooses the mode from the caption and the transcript (`submit_edit.mode`), the trainer can ask for it («тренировка»,
  «не режь паузы», «убери паузы»). A source with little speech is no longer cut blindly: when its talking-head cut would
  keep less than `MEDIA_WORKER_MIN_SPEECH_SHARE` (0.6) of the source, or it has no words at all, the auto stage stops
  with a workout plan (nothing cut) and the model decides even without a caption; a video without speech is no longer
  refused as «no speech». Without the model (no key, a cut answer, overload on the last attempt) such a video is
  rendered whole with a note instead of failing. Exercise titles («Выпады — 12 раз»): the model places them at the word
  where the trainer names the exercise or at the seconds of a caption-list, until the next title; exercises it cannot
  place are named in the description with a hint to add them by a revision with time («подпиши выпады с 0:15 до
  0:45»); revisions add, rename, move and remove titles. The app checks them (at most 20, 40 characters, no control,
  invisible characters or markup, not two at once, seen in the reel) and the worker draws them in a new `title` style of
  `assets/subtitles/style.yaml` (Fira Sans Extra Condensed ExtraBold, capitals, #F2B94B, on a translucent box at the
  edge opposite the speech subtitles, clear of them and of the Instagram zones). `mute` removes the sound of the source
  (a silent track stays) and the speech subtitles. The draft of a workout says so («Черновик тренировки готов…»),
  lists the titles with their time and the notes. A draft longer than `EDITOR_REELS_MAX_DURATION` (3 min) gets a
  note right after the header (Instagram hardly shows such reels to non-followers), not a refusal. Every draft
  description is kept within 920 UTF-16 units (the 1024 of a video caption less room for the link to the source):
  the header and the notes always come first, the changes, lists and the quoted caption follow while they fit, and
  the rest is replaced by «Описание сокращено: не всё поместилось в подпись к видео.»; a workout names at most 4
  titles and 5 untimed exercises and does not quote a caption the titles came from. `hide_words` leaves words out of
  the subtitles only (a phrase the speech recognition made up on music): the video and the sound stay, unlike
  `remove_words`, which in a workout would cut seconds of an exercise; hidden words add up over the versions
  (`Edit.Hide`). `plan.json` keeps `speech_share` — the share of the source the automatic talking-head cut keeps — and
  `min_speech_share`, the worker's threshold; the worker decides by them, the model sees both; a talking-head cut that cannot be
  built (every word a filler, more than 500 fragments) also gives the workout plan instead of «no speech», and the
  app refuses an edit of more than 500 fragments before it reaches the worker.

- The editor (Монтажёр) takes revisions by text, applies the caption and decides disputed repeats (T3.4c). A reply to
  the video draft (and «Правки» → reply) is a new version of the task: the editor's agent (`agents/editor`, Sonnet by
  `LLM_DEFAULT_MODEL`, the editing rules in its cached role prompt, calls counted in `llm_usage`) decides on the transcript and the
  plan of the previous version and answers with the `submit_edit` tool — a structured edit (cut or bring back words,
  trim the start or the end — by seconds of the source for a caption, of the reel for a revision, a word counts by its
  middle — keep the second take of a disputed repeat, correct a subtitle
  word) or a refusal (`cannot` / `unclear`). `internal/editplan` checks the edit against the transcript and the plan
  (indices, candidate IDs, text limits, at least 1 s left, the revision changes something), sends a failed check back
  to the model once, and only a checked `roughcut.Edit` goes to the media worker: word indices, candidate IDs and
  corrected subtitle words (no control or invisible characters, no markup), plus the model's short notes that go only
  into `decisions.log`; the trainer's text never does, and no free text reaches ffmpeg or the subtitles. Revisions add up (`plan.json` keeps the edit, `Plan.Edit`); the new version is rendered from the
  stored transcript of the source — **Whisper is not called again** — under its own keys (`…-v2-reel.mp4`), the
  earlier versions stay. The first version: with the trainer's caption or disputed repeats the worker stops after
  the plan (`planned`), the model decides, and the job is replaced by its render (`editjob.Board.Replace`, same job
  ID); without them the reel is rendered at once without a model call. The decisions and their reasons are in
  `decisions.log`. The draft of a new version says what changed («Новая версия рилс: было 0:45, стало 0:42.»,
  «Обрезал начало: убрал первые 3 с.»); a revision the editor cannot do or did not understand gets «Такое я пока не
  умею…» / «Не понял, что именно поменять…» above the previous draft; a caption that cannot be applied leaves the
  automatic cut with a note. Claude API failures: a refused key, an answer cut by `max_tokens` or too many steps are
  technical failures («Техничка»), the network and overload are retried by the task; a temporary failure of a
  decided render queues the same render again (`editjob.Board.Retry`: no new transcription, no new model call). The
  run ends right after an accepted `submit_edit` (a final tool of `agents.Runtime`), and the first user message is a
  cache breakpoint for every agent.

- The editor (Монтажёр) in Telegram, a deterministic pipeline (T3.4b): a video in «Исходники» (stored by T3.4a)
  becomes the editor's task (`reels-edit`, the S3 key in `media`, the caption kept as the input and shown in the
  draft's description), the trainer gets «Исходник получил, начинаю монтаж. Пришлю черновик в «Продакшн»…». The video
  is edited by a new service **`media-worker`** (`cmd/media-worker`, `internal/mediaworker`, the media image, its own
  container: no ports, nonroot, read-only root, `cpus: 2`, `mem_limit: 3g`, healthcheck by a heartbeat file, only
  S3, Redis and `OPENAI_API_KEY` — no bot tokens, Claude API key or PostgreSQL): download → probe (a picture, sound,
  `MEDIA_WORKER_MAX_SOURCE_DURATION`, default 10 min, refused before the transcription) → Whisper → rough cut plan with
  the default settings (disputed repeats are kept and counted) → the cut, the brand subtitles and the Instagram
  export in **one** ffmpeg pass (1080×1920, H.264 High, yuv420p, CRF 20 capped at 10 Mbit/s, AAC 128k 48 kHz,
  the source frame rate up to 60, `+faststart`; a source that is not 9:16 is padded, `MEDIA_WORKER_FIT=crop` crops)
  → the reel, `plan.json`, `decisions.log` and the source transcript in S3 under `MEDIA_RESULT_PREFIX`, next to the
  source by its message. The app and the worker meet on a Redis board (`internal/editjob`: a stream of jobs with a
  consumer group, job states, results, locks with a heartbeat, a «done» channel). The app's side (`internal/editor`)
  is an executor of the editor's tasks that never blocks a task worker: a run without a result is deferred
  (`tasks.DeferredError`, the attempt is not counted) and the worker's announcement wakes the task
  (`tasks.Service.Wake`); the job is keyed by the task and the version, so retries, restarts of the app or the worker
  and redelivered stream entries never edit twice. The draft is a **video** from the editor's bot in «Продакшн» (or
  the source topic when `TELEGRAM_TOPIC_PRODUCTION_ID` is not set) with a link to the source, the description
  (durations before/after, how much was cut, disputed repeats, the trainer's caption) and «Одобрить / Правки /
  Отклонить»; the file goes through `TELEGRAM_OUTBOX_DIR` and is removed after sending. «Правки» and a reply to
  a video draft answer «Правки текстом к видео появятся на следующем шаге…» (`tasks.ErrVideoRevision`), approval and
  rejection work as for text drafts. Failures (no key, a source that is too long, without sound or speech, missing
  brand fonts, a timeout `EDITOR_JOB_TIMEOUT`, default 45 min) reach the trainer as a short text, details go to the
  worker's log. New settings `MEDIA_RESULT_PREFIX`, `EDITOR_STREAM`, `EDITOR_JOB_TIMEOUT`, `EDITOR_POLL_INTERVAL`,
  `EDITOR_QUEUE_TIMEOUT`, `EDITOR_WORKER_WAIT`, `MEDIA_WORKER_*`; migration `006_video_drafts` (`task_versions.media_key`).
- Editor limits and reports (review of T3.4b): the job timeout counts from the moment a worker took the job
  (`<stream>:started:<id>`), waiting in the queue has its own `EDITOR_QUEUE_TIMEOUT` (3 h); a job not taken while no
  worker sends heartbeats fails after `EDITOR_WORKER_WAIT` (3 min). Setup failures (no key, the key refused, no brand
  fonts, no worker) reach the trainer as one plain text, and the editor's bot posts the code and the task to
  «Техничка» (`teamchat.TechReporter`, `TELEGRAM_TOPIC_TECH_ID`). HDR sources (HLG/PQ) are tone mapped to SDR bt709
  (`zscale`, `tonemap`), the export is always tagged bt709 limited range and stereo; ffmpeg runs with a minimal
  environment, without the worker's keys. A video caption is cut to 1024 characters so the buttons stay on the video;
  leftover reels are removed from the outbox on start; `Wake` wakes only the editor's tasks.
- The media worker still has full rights in Redis and S3 (the shared Redis password, the RustFS admin keys): a Redis
  ACL user and a RustFS user limited to its keys and prefixes are a separate task before the VPS deploy.
- `tasks`: `Executor` returns `tasks.Output` (text and an optional video key); `RoutingExecutor` routes agents to
  their executors; `DeferredError` and `Service.Wake` for work that goes on elsewhere; `TemporaryError` carries the
  trainer's text for a retried failure. Video drafts are sent with a longer lease (20 min) and timeout (15 min), and
  interrupted by stop instead of holding it.
- `ffmpeg.BurnSubtitlesData.Cut` renders a rough cut and the subtitles in one pass (the graph from a file in the
  working directory); `roughcut.Result.Render` and `Segments` give the cut of a plan-only run. `gateway.OutgoingMedia`
  sends a video's width and height and marks it streamable.
- Integration tests: `TestIntegrationPipeline` (real ffmpeg, libass and brand fonts on synthetic clips, a fake speech
  recognition; checks the export), run by `make test-integration` (needs ffmpeg on the host) and inside the media
  image in CI; `TestIntegrationEditorWorkerExchange` / `…Failure` (app ↔ worker through a real Redis and S3 with a fake
  pipeline), `TestIntegrationBoard*`, `TestIntegrationDeferredVideoDraft`.

- Video intake in the team chat (T3.4a, `internal/media`, `teamchat`): a video for the editor (topic «Исходники» or
  a mention of the editor's bot; a video or a video file) is downloaded by the gateway and copied to S3 right away,
  in the event's slot, under `<MEDIA_KEY_PREFIX>/<chat id>/<message id>/<file_unique_id>.<ext>` (the extension and
  the content type come from a known video MIME type, the file name only gives a known extension; unsafe file ids
  are refused), with `MEDIA_UPLOAD_TIMEOUT`; the editor's bot answers «Исходник получил и сохранил…», no task is
  created yet (editing is T3.4b, it reads the file back with `media.Store.Download`). A redelivered message writes
  the same key and is answered once (the gateway's mark in Redis). Voice messages and video notes are not processed
  on purpose (the trainer dictates text) and get «Голосовые не обрабатываю — продиктуйте текст…»; photos, audio
  files and videos for other roles get an honest answer; none of them is downloaded (`WantsMedia`). A video above
  `TELEGRAM_MAX_FILE_SIZE`, a failed download or a failed copy get an answer, details go to the log without paths.
  `s3.Client.PutObject` / `GetObject`, `gateway.Media.WithLocalFile` (a local file for handler tests). New settings
  `MEDIA_KEY_PREFIX`, `MEDIA_UPLOAD_TIMEOUT`.
- `media.Store.Download(ctx, key, dir, maxSize)` for the editor (T3.4b): the local copy reports its `Size`, an
  object above `maxSize` is `ErrFileTooLarge` and leaves no file on disk, a `maxSize` that is not positive is
  `ErrInvalidLimit`.
- Media slots in the gateway: events whose file is downloaded (videos for the editor) take one of
  `TELEGRAM_MEDIA_WORKERS` (default 2) slots instead of `TELEGRAM_WORKERS`, so videos do not delay text messages.
- S3 integration tests against RustFS (`internal/s3test`, `make s3-test-up` / `s3-test-down`): `make test-integration`
  starts a throwaway RustFS container (the compose image, published on 127.0.0.1 only, outside the compose
  project) and removes it at the end; each test gets its own bucket. `TestIntegrationClientObjects` (put/get,
  overwrite, `NoSuchKey` → `s3.ErrObjectNotFound`, a multipart upload) and `TestIntegrationStoreSaveAndDownload`.
- A video in «Исходники» addressed to another bot (a mention or a reply) gets «Уберите упоминание другого бота —
  видео монтирует Монтажёр.»; a video for another role with a caption also gets the caption note, as photos do. After
  copying a video the handler tries to answer even when the app is stopping (a context without the cancellation,
  10 s timeout); the gateway may have stopped waiting for it by then, so the answer is not guaranteed.

- Integration tests of the Telegram gateway's Redis store (T1.7, `internal/gateway/store_integration_test.go`, run
  by `make test-integration` on `internal/redistest`): the offset is saved, read, overwritten and kept per bot and
  does not expire; a corrupted offset is a parse error; a repeated `MarkSeen` returns false, after `Unmark` the event
  is new again; the mark has a TTL of at most 48 hours. The store takes a key prefix (empty in production, so the
  keys `telegram:offset:<bot id>` and `telegram:seen:<key>` are unchanged; `redistest.Prefix` in tests).
- `docs/MVP-BACKLOG.md` and `docs/PLAN.md`: follow-up (technical debt) tasks with priority and deadline — T1.6 `KB_ROOT`
  from `.env` for `make kb-*`, T1.7 integration tests of the Telegram gateway's Redis store on `internal/redistest`,
  T3.6 replacing `whisper-1` before OpenAI shuts it down on 2027-02-26 (main candidate ElevenLabs Scribe, compared on
  Russian speech first). Wording refined after review: what exactly ignores `KB_ROOT` in the image, which files
  T1.6 updates, how T1.7 tests are named, where T3.6 records its choice.
- Telegram ⇄ tasks (M1, `internal/teamchat`): the gateway's events become tasks and decisions, drafts come back to
  the group. A text message creates a task for the target role's agent (key: chat id + message id; the draft goes
  to the message's topic) and gets a 👀 reaction (in the background, 3 s timeout) instead of an extra reply;
  a forwarded text reaches the agent in a `<forwarded_message>` block marked as data. The editor and the designer
  are not connected yet: they answer with a fixed text, without an agent run, a draft or buttons. A reply to any
  part of the latest draft is a revision, idempotent by the reply message; another reply while the new version is
  being made gets «Уже готовлю новую версию…», a reply to an approved, rejected or failed draft an explanation, to
  an old draft «Ответьте на последний черновик», to any other message — a new task. «Одобрить / Отклонить» are
  answered right after the decision is stored (the draft is closed in the background), «Правки» asks to reply with
  the revision; a button counts only on the draft message of its task and version. `/status` (tasks by status,
  LLM usage for 7 days), `/plan` and `/idea <text>` (marketer tasks of kind `plan` / `idea`) are the marketer's;
  `/pause` answers that it is not supported yet, other commands get the list of commands. Voice messages, videos
  and photos get an honest «not processed yet» answer at once: the gateway does not download them. Errors reach
  the trainer as `tasks.UserMessage`. `teamchat.Notifier` sends drafts from the agent's bot with the buttons on the
  last part of a long draft («Версия N» heads revisions), removes the buttons of a decided draft and answers it
  with «Одобрено.» / «Отклонено.» / «Принял правку…» (a duplicate only loses its buttons), and tells about failed
  tasks. Without bot tokens the notifier is the log one, as before.
- Migration `005_draft_parts`: `task_versions.draft_part_message_ids` (earlier parts of a long draft; a failed part
  makes the next delivery send all parts again, and the parts already sent become old messages of the version) and
  `task_feedback.source_message_id` (a revision remembers its reply message).
- `tasks.ErrDraftNotReady`: a reply to a part of a draft that is still being sent; a button pressed before the draft
  is stored gets «Черновик ещё сохраняется, нажмите ещё раз». `gateway.Event.ReplyToRole` and `Event.IsCommand`
  (a `bot_command` entity at the start): only such messages are commands, so «/2 подхода убрать» stays a revision.
- On stop the gateway and the workers stop before the task service and the team chat handler wait for their
  background work (the wait hooks are registered in the constructors).
- Team agents `marketer` and `copywriter` (working drafts with `search_knowledge_base` and `brand-knowledge`; the
  brand voice comes in T2.1).
- `gateway.Sender.SendTextParts` (IDs of all parts) and `gateway.MediaFilter` (a handler that does not process files
  yet: the gateway does not download them).
- `gateway.Sender.React` and the Bot API client's `setMessageReaction`.
- Agents can search the brand knowledge base: the `search_knowledge_base` tool (`internal/knowledge/kbtool`) is registered
  in `agents.ToolsGroup` in the app and `agent-run`; an agent gets it only when `tools:` of its `agent.md` lists it.
  Fragments come in `<fragment source="…" title="…" kind="…" score="…">` tags with `<` and `&` escaped in the content
  and one-line, length-limited attributes, so a fragment cannot break out of its tag; the model is told that fragments
  are data, not instructions. A call is limited to 30 seconds, `limit` 1–20 (default 5) and about 16 000 runes of
  fragments with titles and sources: short fragments stay whole, long ones share the rest and are cut at a word
  boundary. Bad arguments, timeouts and database/embeddings errors reach the model as an `is_error` tool result
  (infrastructure errors are also logged); "nothing found" is a normal result.
  Without `OPENAI_API_KEY` the app starts, the tool answers that the knowledge base is unavailable and the registry
  warns on start about every agent that lists it (tools may implement `Available() error` for this).
- Shared skill `brand-knowledge`; the `agents/_example` template lists `search_knowledge_base` and the skill.
- Telegram gateway (T1.2, `internal/gateway`): four team bots (marketer, copywriter, editor, designer) in one service
  through the local Bot API server. Only the team supergroup (`TELEGRAM_GROUP_ID`) and users from
  `TELEGRAM_ALLOWED_USER_IDS` are heard, everything else is silently ignored. Messages are routed to a role by
  @mention, reply to a bot, then topic («Исходники» → editor, the rest → marketer); `/plan`, `/idea`, `/status`,
  `/pause` (also `/cmd@bot`) are passed as commands. Text, voice, audio, video, video notes, video documents and
  photos are accepted; media up to `TELEGRAM_MAX_FILE_SIZE` (2 GiB) are downloaded with `getFile`, and the path is
  accepted only inside `TELEGRAM_FILES_DIR` (no `..` or symlinks out, via `os.Root`); consumers read it with
  `Media.Open`, the path with the token is not exported. Messages on behalf of a chat and from bots are ignored,
  forwarded ones are marked `Forwarded`. Only the marketer receives group messages, the other bots only their
  button callbacks, handled in their own pool; events are marked in Redis (unmarked if the handler fails) and
  offsets are kept in Redis, so a restart does not handle an update twice. A handler panic is logged and does not
  stop the process. A bot whose token is rejected is stopped, the others keep working. Events go to
  `gateway.Handler` (default: a short acknowledgement in the same topic until the task queue is connected);
  `gateway.Sender` sends text (split above 4096 characters), buttons, video/photo/document only from
  `TELEGRAM_OUTBOX_DIR` (created on start, 0700), and edits on behalf of a role. Polling never waits for a busy
  handler: accepted events queue (up to 256) for their pool, and the marketer starts polling once the other bots
  are connected. Without bot tokens the gateway is
  off and the app starts as before.
- Bot API client (`internal/providers/telegram`): getMe, getUpdates, sendMessage, edit, answerCallbackQuery,
  sendVideo/sendPhoto/sendDocument streamed from a local file, getFile; retries 429 with `retry_after`, 5xx and network
  errors; the token is masked in errors and never logged, requests go only to the configured address (no proxy
  from the environment, no redirects).
- Tasks and approval (T1.3, `internal/tasks`): tasks idempotent by the source message (chat id, message id),
  statuses `queued → running → awaiting_approval → approved | rejected`, a revision queues the task again
  (version + 1), `failed`; a failed revision sends the previous draft again with the reason. Transitions are
  validated and applied under `SELECT ... FOR UPDATE`; every run has a random `run_id`, so only its worker stores the
  outcome (migration `004_tasks`: `tasks`, `task_versions`, `task_feedback`). Redis Streams queue with a consumer
  group, `XAUTOCLAIM` of dead workers' messages, delayed retries with exponential backoff, a sweeper that re-queues
  what the queue lost without duplicating it, graceful shutdown that keeps finished runs (`TASKS_*` config).
  Refusals and max_tokens are not retried; a panicking agent does not crash the process. Draft delivery is claimed
  atomically, at least once (a duplicate loses its buttons), and retried up to `TASKS_DELIVERY_ATTEMPTS`. Approve / revise / reject with
  `callback_data` `t:<id>:<version>:<a|r|x>`, revision by a reply to the draft; stale versions and repeated presses
  are refused. The previous version and the revision reach the agent tagged as data. Approved revisions are saved
  to the knowledge base as the trainer's corrections. The trainer sees error classes, not internal errors.
  `StatusReport` for `/status` (tasks by status and LLM usage). Telegram is connected through `tasks.Notifier`;
  until then drafts go to the log.
- `make test-integration` starts a throwaway Redis for queue tests and removes it at the end.
- `docs/M0-MANUAL.md`: step-by-step manual check of the stack, LLM layer, knowledge base, transcription and Bot API with real keys.
- Docker Compose stack: app, one-shot `migrate` service, PostgreSQL with pgvector, Redis (password-protected), RustFS (S3);
  local Telegram Bot API server under the `telegram` profile. Only app and postgres are published, on 127.0.0.1 only.
  All images are pinned by digest.
- Multi-stage Dockerfile with a distroless non-root runtime image.
- Providers for PostgreSQL (pgxpool), Redis (go-redis) and S3 (minio-go) with connection checks on start.
- SQL migrations with golang-migrate (`migrations/NNN_name.up.sql` / `.down.sql`): `make migrate` (up) and
  `make migrate-down` (one step); applied only by `cmd/migrate`, outside the fx lifecycle and with no start timeout.
- HTTP endpoints `/healthz` (liveness) and `/readyz` (statuses of dependencies registered in the `readiness` fx group).
- HTTP server timeouts and fx start/stop timeouts in config; the app exits with code 1 if the HTTP server fails.
- `TELEGRAM_BOT_API_URL` config for the upcoming Telegram integration.
- Make targets `up`, `down`, `logs`, `migrate`, `migrate-down`; tests run with `-race`.
- Transcription (T3.1): `transcribe -in video.mp4 [-lang ru] [-out result.json]` prints JSON with the text, segments and
  word timestamps (seconds) and an ISO language code. ffmpeg extracts mono 16 kHz MP3 from local files only (`file:`
  inputs, `-protocol_whitelist file`, timeout `FFMPEG_TIMEOUT`); long audio is split in pauses
  (`TRANSCRIPTION_SILENCE_*`) or with an overlap to fit the 25 MB Whisper limit and merged without repeating
  the overlap. Segments Whisper hallucinates on silence or music are dropped and logged. The Whisper client retries
  429, 500/502/503 and connection errors before the request is sent; it does not retry timeouts, 504 or failures
  after the body was sent, where the request was likely processed (a retried 5xx still may repeat one). Config:
  `OPENAI_API_KEY`, `OPENAI_BASE_URL`, `WHISPER_*`, read by the command only; without a key it fails before
  preparing the audio.
- Rough cut (T3.2): `roughcut -in video.mp4 [-transcript transcript.json] [-out dir] [-plan-only] [-plan plan.json]`
  removes pauses longer than `ROUGHCUT_MAX_PAUSE` (400ms, margins kept around words), filler sounds from
  `ROUGHCUT_FILLERS` and clearly failed takes: a word broken off and restarted after a pause, or an unfinished start
  said again and continued; the last take is kept. Complete repeats (rhythm, enumerations, a finished sentence said
  again) are not cut but listed as `candidates` for the editor, each with its words and the ready cut interval;
  `-accept 0,2` (`CutData.AcceptCandidates`) rebuilds the plan with the chosen ones cut. Writes `plan.json` (edit decision list: kept
  intervals, cuts with reasons, take decisions, candidates; editable and rendered again with `-plan`, which needs
  `-transcript`), `decisions.log` (Russian, why every take was removed), `transcript.json` (T3.1 format on the new
  timeline, segment punctuation kept and moved or capitalized around cut words, for subtitles) and `roughcut.mp4` (H.264 + AAC, source resolution and
  rotation). The source is decoded once (`split`/`asplit`), converted to its nominal frame rate kept as a rational
  (30000/1001) and cut by frame numbers on the audio timeline (audio and file `start_time` respected), so picture, sound and subtitles stay in sync on
  variable frame rate phone videos; the filter graph goes to ffmpeg as a file; at most 500 fragments; 10 ms audio
  fades at joints. A video without sound is refused before anything is written; an old `roughcut.mp4` is removed
  before a new run writes its results. Without `-transcript` it transcribes the video first. `make roughcut`; the
  binary is in the `media` image (`--entrypoint /app/roughcut`); CI renders synthetic clips on the runner and inside
  the image, and checks rotation, a video without sound and peak memory (1080x1920, 120 s, 60 fragments, cgroup peak < 800 MiB).
- Subtitles in the brand style (T3.3): `subtitles -in video.mp4 -transcript result.json -out reel.mp4` burns Reels
  subtitles (ASS via libass, 1080×1920, H.264 + AAC; other sizes padded or cropped with `-fit`), `-ass-only` writes
  only the `.ass`. The video is rendered to a temporary file next to the output and renamed on success. Short 1–2 line
  subtitles broken at sentence ends, segment ends, pauses and commas (not before a short tail, which is glued back),
  prepositions kept with the next word, numbers with their unit, counting never glued; punctuation aligned from Whisper
  segments per segment by time; timing within 0.1 s of the speech, no overlaps. Key words (numbers with units, the
  trainer's dictionary, otherwise the longest word of 7+ letters, not in two subtitles in a row) in an accent font and
  color, on a line of their own in a long phrase, or an explicit list (`-accents`); optional karaoke highlight.
  Default look: small ivory Manrope Medium, warm yellow Fira Sans Extra Condensed ExtraBold capitals, no outline,
  a top vignette (even 60 % under the subtitles, then a fade) and a light shadow, at the top below the Instagram bar. Style from YAML (`-style`,
  `SUBTITLES_STYLE_FILE`; default in `assets/subtitles/style.yaml`), validated against the Instagram interface zones.
  Fonts (SIL OFL) in `assets/fonts`, in the media image at `/app/fonts`; a font fallback by libass is reported
  (exit code 2). `make subtitles`; `subtitles.Service` for the Montage agent.
- Docker target `media` (alpine + ffmpeg 8.1, non-root, `WORKDIR /work`) with the `transcribe` binary;
  `make transcribe`, `make media-image`.
- CI: ffmpeg integration tests in `check`; `media-image` job builds the media target, runs the ffmpeg tests inside it
  and extracts audio from a generated clip; it also renders subtitles inside the image (tests and the CLI) and checks
  the output size, codecs, text position and that the brand fonts were used.
- CI: `tidy` job that commits `go mod tidy` results to `feature/**` branches and re-runs checks on the new commit;
  `compose-smoke` job; actions pinned by SHA with least-privilege permissions.
- LLM layer: thin Claude Messages API client (`ANTHROPIC_*` config, retries on 429/5xx with exponential backoff);
  the app starts without `ANTHROPIC_API_KEY` and the Claude API is not a `/readyz` dependency.
- Agent registry: an agent is a folder `agents/<name>/` with `agent.md` (YAML frontmatter + role prompt);
  validated on start (`AGENTS_DIR`). Directories starting with `_` are templates and are not loaded:
  `agents/_example/`.
- Shared skills `skills/<skill>/SKILL.md` (`SKILLS_DIR`), listed by agents in `skills:`; per-agent additions to a
  skill in `skill_overrides` of `agent.md`, appended when the agent loads the skill. Optional local skills in
  `agents/<name>/skills/`; a local skill named like a shared one, or an override of an unlisted skill, fails the start.
- Project safety rules (`agents.SafetyRules`) in the system prompt of every agent.
- Agent runtime: tool use loop with a turn limit, built-in `load_skill` tool (skill bodies are loaded on demand),
  tools registered through the fx value group `agent_tools`, tool errors returned to the model as `is_error`.
- LLM usage accounting: migration `002_llm_usage`, a record per API call (tokens, cache tokens, cost, duration,
  request id), prices per model in `LLM_PRICES`, `llmusage.Service.UsageSummary` by agent and model.
- `cmd/agent-run` CLI and `make agent-run AGENT=... PROMPT=...` for manual checks with a real key.
- Agent runs handle every stop reason: `max_tokens` (and a full context window) returns `ErrMaxTokens`, `refusal`
  returns `ErrRefusal`, an unknown one `ErrInvalidResponse`, each with the partial result whose history has no
  unanswered `tool_use`; `pause_turn` is continued.
- Usage keeps both the requested and the response model; the cost is calculated by the requested one. Usage is
  recorded even if the run's context is cancelled after a billed call.
- Integration tests against PostgreSQL from compose (`internal/pgtest`, `INTEGRATION=1`, `make test-integration`),
  run in the CI job `compose-smoke`.
- CI: `check` requires new migrations to be numbered above the latest migration in `main`.
- `docs/SETUP.md`: setup from scratch on macOS and a Linux VPS, reference of every `.env` variable, where to get the
  API keys, `KB_ROOT` layout, start/stop/reset and common problems.
- `make m0-check` (`scripts/m0-check.sh`): end-to-end M0 check of the environment, the stack (`/readyz`, migrations),
  an agent run, knowledge base ingest/search/delete, transcription (`M0_VIDEO=...`) and the Telegram Bot API
  (optional `getMe` of a test bot with `M0_BOT_TOKEN`); steps without keys are skipped. It never prints secrets,
  masks them in its logs, reads `.env` without executing it, and removes only what it created: a uniquely named
  temporary agent, folder in `KB_ROOT` and knowledge base document (an existing one is a FAIL, never touched),
  also on Ctrl-C (exit code 130). Summary in `m0-results/report.md` (with LLM usage and image versions). CI runs it
  without keys in `compose-smoke`, after shellcheck.

- Brand knowledge base (`internal/knowledge`): documents split into chunks with embeddings (pgvector, HNSW, cosine),
  search with kind filter (HNSW iterative scan) among vectors of the current embedding model; ingest is idempotent and
  re-indexes a document when its text, the embedding model or the chunker version changes (advisory lock per source);
  limits of 1,000,000 characters and 1000 chunks per document. Trainer's corrections with exact similarity search per
  agent and task kind for few-shot examples; a correction is saved even when embeddings are unavailable.
  `search_knowledge_base` tool function for agents. Migration `003_knowledge_base`.
- Text extraction from `.md`, `.txt`, `.docx` (headings, lists and text boxes kept) and `.pdf` (text layer only), files
  up to 32 MB. PDF parsing is hardened against hostile files: own page-tree walk (at most 1000 pages, no trust in
  `/Count`, `/Kids` cycles rejected), streams inflated through a limit, glyph limits, 30 s timeout.
- Embeddings client for the OpenAI Embeddings API (`EMBEDDINGS_MODEL`, default `text-embedding-3-small`) with batching
  (at most 2048 inputs) and retries on 429/5xx and network errors (honouring `retry-after-ms` / `Retry-After`; no retry
  on `insufficient_quota`); the app starts without `OPENAI_API_KEY`. Shared `OPENAI_API_KEY` / `OPENAI_BASE_URL` config.
- `kb` CLI (`cmd/kb`): `kb ingest <path> [-kind brand]`, `kb search "<query>" [-limit 5]`, `kb delete <source>`,
  `kb reembed` (fills in missing vectors and moves documents and corrections to the current model); make targets
  `kb-ingest`, `kb-search`, `kb-delete`, `kb-reembed`.

### Changed

- `reel render` times the topic from the end the hook is actually shown to (after a subtitle shortens it), so render
  and `reel measure` agree on it; `measure.json` gives the topic title `shown` — its seconds on the screen by
  `timeline.json` (under 1.5 s the topic flashes by).

- Editor workflow after the live run of 04.12 (W2.4, documents and prompts only): the topic and the coloured hook text
  are preferably 2 lines of at most 20 characters (3 only when it does not fit otherwise); the teaser is 2–3.5 s and a
  close-up (`opening.teaser.zoom` about 1.3), and so is the climax that repeats the teaser or turns the reel; a question
  or a short phrase that fits in 2 lines is one subtitle of 2 lines, not two in a row (the critic's M1). When the critic
  approves but a MEDIUM finding names a fix in `cut.json`, `/reel` and `/reel-fix` run one more round with it (marked
  «доп. круг по MEDIUM» in `report.md`); a new version with CRITICAL or HIGH does not replace the approved one. A hook or
  topic line of up to 20 characters that overflows the frame is a `[render]` finding — the editor splits a line only
  when `reel validate` reports its width. A word Whisper merged from a repeat or a stammer (`suspect`/`bursts` in
  `transcript.json`, `measure.suspect_words`) is taken from another take or cut by the editor, and is a HIGH H1 for the
  critic unless there is no other take and the word is only stretched.
- `reel` (W2.2): `subtitle_reveal` left empty is `phrase` (it was `words`); the words not said yet are 45 % more
  transparent than the style (seen at about 55 %, were 65 % — almost unseen on a light wall); a subtitle starting under
  the hook is no longer shifted to its end or hidden (`under_hook` `shifted`/`hidden` are gone). At a joint of a reel the
  quiet ending of a word after a short closure (up to 60 ms, over the ending level, up to 0.3 s) stays in the piece
  (the final «х» of a word was cut off), and so does a quiet start before a short hole, also at a pause compressed
  inside a piece, never into the removed word; `reel measure` does not count it as a pause.
- The jump-cut zoom is stronger and hides the joints as the trainer does it (T3.25): `MEDIA_WORKER_ZOOM` defaults to
  30 % (1.3×, at most 40), the framing changes at every second joint and always at the joint where a section starts
  (its question); the decisions log tells how many joints change the framing and the colour of the draft.

- The editor's cut sounds whole and dense (T3.19b). The cut points are placed by the level of the source sound (RMS
  in 10 ms windows, `ffmpeg.Runner.AudioLevels`, about a second for a 4-minute source, not read for a given plan or a
  workout; `roughcut` levels.go): the speech is found up to 0.3 s past Whisper's word edges (an eaten ending, a late
  start, the closure of a stop, a decay into digital silence), a pause heard longer than `ROUGHCUT_MAX_PAUSE` (now
  300ms, was 400ms; a `.env` that still says 400ms keeps it) is compressed to a breath of 0.15 s (± half a frame): the
  tail ends at the quietest frame 0.06–0.10 s after the sound (the latest of equals), the next phrase starts at least
  0.04 s before its sound; breaths and room noise between the phrases are cut; around a removed word the tail is the
  same, the next word starts at its quietest frame, and too little silence is made up to the breath. Without a usable
  level the margins around the words (now 0.12/0.18 s, were 0.08/0.12) are used. The 10 ms fades at every joint stay
  (no clicks, the length unchanged). `decisions.log` has the levels (noise p10, loud speech p95, the threshold of
  speech, dBFS), how the cut points were placed and how many pauses longer than 0.3 s are left (`plan.json`:
  `sound_levels`, `sound_cuts`, `long_pauses`). Whisper also stretches words into the silence (an end late by 0.35 s,
  a start early by 0.3 s, both edges meeting inside a real pause): when nothing is heard at Whisper's edge, the silence
  inside the word is cut off too (at most 0.4 s, at least 0.08 s of the word left; a word silent all that way goes to
  that bound), so such a pause is compressed to the breath as well, also for short words and edges that meet; only
  real silence counts inside a word (at most 5 dB over the floor), so a quiet ending under the threshold of speech (a
  fricative) is kept; a cut never passes the middle of a kept word (the subtitles keep it); the same holds around
  removed words. The noise floor is taken
  from the windows above −100 dBFS (digital silence of a gate no longer drags the threshold under the room noise of
  the other pauses), or held at −90 dBFS when those windows are only speech. The editor's length check (±15 %) and
  «Длина рилс» in `decisions.log` estimate the worker's reel (the plan here × the worker's plan / the same edit counted
  here), not the plan counted by the margins.
- The loudness of a draft is −14 ± 0.5 LUFS with the true peak at most −1.0 dBTP after AAC (T3.19b): the limiter took
  the loudness 1–2 LU under the target, so before the render the sound of the cut alone (no picture, seconds) runs
  through the same chain and is measured, and the gain is corrected by the miss (up to 3 passes, the secant after the
  first, ±12 dB at most); the limiter works oversampled to 192 kHz (the review saw +1.5 dBTP after AAC at 48 kHz); the
  rendered file is measured, and `decisions.log` has that measurement («итог … LUFS, true peak … dBTP»), not the
  target. The sound of a draft is AAC 192k (at 128k the encoder pushed the true peak of bright bursts up by 4+ dB); a
  file still above −1.0 dBTP gets its sound made again from the source with the ceiling of the limiter lower by
  the overshoot + 0.5 dB (at most 3 dB) and the gain fitted again by passes over the sound alone (a lower ceiling
  presses the speech too); the video is copied, `+faststart`; so the loudness stays at the target (lowering the whole
  sound took it under −14.5 LUFS). A failed measuring pass is logged, the draft is rendered
  with the gain by the measurement of the source; a failed peak pass does not fail the job either: the file is the
  render as it was and `decisions.log` says so («снизить пики после кодека не удалось, файл оставлен как есть»); a
  correction that reached ±12 dB is marked («упёрлась в предел — громкость может не попасть в цель»).
- An edit renders faster (T3.19b): a cut decodes only what it keeps. Neighbouring segments (gaps under 3 s) are a
  group, each group is its own input of the source seeked to 0.5 s before it and read to 0.5 s after it; the inputs
  fit a memory budget of their decoders (~1.3 GiB: 7 for 4K 8-bit, 4 for 4K 10-bit, 8 for 1080p, two threads each; more
  groups are merged where the gaps are the shortest); a group near the start is decoded from the start. Frame accuracy,
  the sync, HDR and the sound are unchanged (`TestRunnerRenderSeeksGroups`, the sync and zoom tests). A one-minute
  draft from a 4-minute 4K source, sparse layout: 96.5 s before, about 60 s after on the CI runner (2 CPUs,
  `subtitles.TestRenderSpeedLongSource`, which also measures a dense one-take layout and the memory of ffmpeg and
  checks the sparse render against the full decode of the source in the same run, at most 2.0 of it (1.6 now,
  about 2.7 when the whole source was decoded; the CI step now fails on any failed render benchmark);
  `TestRenderSpeedMemoryHDR` — 4K 10-bit HEVC). For a 4K HDR (10-bit HEVC) source with a sparse selection the gain is
  small (a 22 s reel of 11 far pieces: 94 s, 4.3 s per second of the reel): every piece is seeked to and decoded from
  its keyframe, and the tone mapping costs the same; rendering such pieces in batches or from a 1080p copy is a
  separate task.
- `EDITOR_REELS_TARGET_DURATION` defaults to `60s` (T3.20): a talking head longer than 66 s after the cleaning is
  shortened by the editor's model to 30–60 s by the trainer's structure (an intro or the hook, each point — a question
  or a thesis and the gist of the answer — with its heading, the finale). `REELS_END_CARD` defaults to `false`; the
  Instagram handle and the end card are drawn only by `style-words.yaml`.
- `MEDIA_WORKER_MIN_SPEECH_SHARE` defaults to 0.35 instead of 0.6 (T3.19a): the trainer's talking heads keep
  0.44–0.58 of the source, a workout 0.26, music 0.01 — a usual talking head (0.583) was planned as a workout.
- The draft names the failed takes in «вырезал … (паузы, оговорки и неудачные дубли)» only when some were cut (the
  worker's retakes, the editor's cleaning or a disputed repeat cut), otherwise «(паузы и оговорки)»; so do the notes of
  a long talking head.
- The model's hook title starts with a small letter like the reference reels: unless its first word has another
  capital (an abbreviation, CamelCase) or the trainer dictated the text, the first letter is lowered (T3.19a); the
  screen notes keep their case.
- A reel out of its length tells the model exactly how many seconds to cut or bring back and names phrases of about
  that length, so the second attempt gets the length (T3.19a).

- The default subtitle style follows the reference reels (T3.17): one word at a time (a number with its unit together,
  every quantity of its own — «3 подхода» | «10 повторений» —, «10 000 шагов» as one, a word shorter than 0.15 s with
  the next one, no blinking between words, a dash said apart not shown), in small letters without the punctuation of
  its sentence and the quotes, small black Manrope Medium 48 px on an opaque white plate with 9 px padding (ASS
  BorderStyle 3, so the plate always fits the word) at the left Instagram margin right under the hook (x 140, y 600),
  no accents and no vignette (`layout.mode: word`, section `word_box`); the hook and the notes get a 3 px shadow of
  75 % black (`hook.shadow`). The phrase style of before is kept as
  `assets/subtitles/style-phrase.yaml` (`/app/subtitles-style-phrase.yaml` in the media image, `SUBTITLES_STYLE_FILE`
  switches to it). A custom style file without `layout.mode` now gets the word layout: add `layout.mode: phrase` and
  `vignette.enabled: true` to keep the phrases (the handle places itself by the layout). Hidden and corrected subtitle words work in both layouts. The style
  validation keeps the plate, the hook with the notes, the exercise titles and the handle clear of each other and of
  the Instagram zones.

- `EDITOR_REELS_TARGET_DURATION` defaults to `0`: the trainer's talking reels are 2–3 minutes, so a reel is not
  shortened unless the trainer asks for a length in the caption or a revision («сделай 40 секунд», `target_seconds`);
  without a caption the model is called only for the hook title, and no «longer than recommended» note is added. Set
  `60s` to bring the editorial cut of T3.16a back.
- Faster render of the editor's drafts (T3.11): about 3 times faster on the same machine. The draft is at most 30 fps
  (`roughcut.MaxFrameRate`: 60 → 30, 59.94 → 29.97, 50 → 25; 25 and 30 fps are kept), and the plan, the frame cuts and
  the subtitles use that rate; at 60 → 30 every reel frame is the source frame of the sound's time (fps `round=up`, the
  video moved 1/8 frame earlier for container rounding; `round=down` took the next frame, 1/60 s early). The frame is
  scaled to 1080×1920 right after the cut and an HDR (HLG/PQ) picture is tone mapped after the scaling, not on the 4K
  frame; the export uses x264 `veryfast` instead of `medium` (CRF 20, VBV 10 Mbit/s as before). CI (job media-image,
  ffmpeg 8.1, 2 CPUs, a 4K 60 fps 10-bit HEVC HLG source at 50 Mbit/s with grain): a draft with a rough cut takes 3.5 s of
  render per second of the reel, a whole source (a workout) 2.95 s per second, so 10 minutes of 4K60 take about
  30 minutes. Before T3.11 the same benchmark in CI took 9.8 s per second of the reel, on an easier 13 Mbit/s source
  (2.8 times slower; locally on ffmpeg 6.1 7.5 → 2.7 s at 50 Mbit/s). The defaults are raised:
  `MEDIA_WORKER_FFMPEG_TIMEOUT` 30m → 45m, `EDITOR_JOB_TIMEOUT` 45m → 70m. `TestRenderSpeed` measures it in CI and
  `TestBurnSubtitlesWithFFmpegToneMap` compares the colours of the new order with the old one for HLG and PQ.
- The editor's prompt lists the transcript by phrases of at most 8 words (word index ranges, the start in the source,
  the length, the start in the reel or why they are cut) instead of a line per word: over 3 times shorter, the model
  still cuts by word indices. The
  editor's refusal texts name «сократить до нужной длины» among what it can do.
- Dead ends point to `/help`: an unknown command answers «Такой команды нет. Команды — /help.» instead of listing
  every command; the editor's answer to a text, the designer's stub and the answers to voice messages, video notes,
  photos and audio files end with a pointer to `/help`. `/help`, `/start`, `/feedback` and `/onboard` are team commands
  of the marketer now.
- Executor routes are a value group: a module provides `tasks.Route{Agent, Kind, Executor}` with
  `tasks.RoutesGroup` instead of decorating `tasks.Executor` (the editor moved to it); a route of an agent and a kind
  wins over a route of the agent. `tasks.Draft` and `tasks.CloseDraftData` carry the task kind.
- Closing tags of prompt data blocks are matched by one helper (`pkg/helpers.ClosingTag`) in tasks, teamchat, editplan
  and ideas, now also with spaces inside the tag (`< /trainer_revision >`).
- `agents.Runtime` marks the end of the first user message with `cache_control` for every agent: runs with several
  turns read the task from the cache, single-turn runs pay the cache write.

- A revision of a video draft is no longer refused (`tasks.ErrVideoRevision` and its text are removed): «Правки» under
  a video draft asks to reply with the revision («Ответьте на видео текстом правки, например: …»), the caption of a
  source is taken as a wish for the edit («Подпись учту как пожелание к монтажу.»), `tasks.ExecuteData.Revision` carries
  the revision text to executors that do not use the prompt. The worker skips a delivery of a job stage that was
  replaced; plan candidates have `later_words`.

- The answer to a voice message or a video note: «Голосовые и кружки не обрабатываю — продиктуйте текст…»; to a video
  above `TELEGRAM_MAX_FILE_SIZE`: «Файл больше лимита 2 ГБ: …» (the limit in ГБ/МБ, with a comma).
- A text message to the editor gets a hint to send a video to «Исходники» instead of the stub (the designer's stub
  stays).

- The application uses `teamchat.Module` instead of `tasks.LogNotifierModule`: the gateway no longer answers with
  the «Принял…» acknowledgement (`gateway.AckHandler` stays the default of the gateway module alone).
  `tasks.CloseDraftData` has the draft's `TopicID`; `tasks.Notifier.SendDraft` returns `tasks.SentDraft` (the
  message with the buttons and the earlier parts); `Approve`, `Reject` and `RequestRevision` close the draft in the
  background.
- The app and `agent-run` now parse `EMBEDDINGS_*` (defaults as before) and include the knowledge base service:
  an invalid value fails their start.
- The knowledge base CLI `kb` is in the app image (`/app/kb`): `make kb-ingest|kb-search|kb-delete|kb-reembed` run it
  through `docker compose run` (`scripts/kb.sh`), so Go is no longer needed on the host. `./kb` is mounted read-only at
  `/kb` (`KB_ROOT=/kb`), `KB_PATH` is given as on the host and must be inside `./kb`; the container runs as the host
  user's uid:gid (never root). `KB_HOST=1 make kb-*` keeps the `go run` on the host. Before the run the script stops
  with a hint if the image is not built or postgres is not running, and warns when the code changed after the image
  was built. `kb search` and `kb delete` accept `--` before the argument (`make kb-search Q="-5 кг"`). CI checks the
  paths, the `extract-pdf` child process inside the distroless image and a full ingest without the OpenAI key.
- `TELEGRAM_BOT_API_URL` defaults to the compose service `http://telegram-bot-api:8081`; `app` in compose gets the
  supplementary group `101` of the Bot API server, which creates downloaded media with mode 0640.
- `/readyz` lists `telegram`: it fails only when Telegram rejected a bot token (401).
- `make m0-check` masks the bot tokens (`TELEGRAM_*_TOKEN`) in its logs.
- `kb ingest` takes files only from `KB_ROOT` (default `./kb`, ignored by git and docker): a document's source is its
  path relative to it, so the same file always gets the same source and same-named files of different folders no
  longer overwrite each other; a file outside `KB_ROOT` is an error. Changing the kind of an existing document needs
  `-force`; without `-kind` the stored kind is kept. Files are walked and read through `os.Root`: a symlink leading
  outside `KB_ROOT` is never read (skipped in folders, an error when named).
- `pgtest.Connect` gives every integration test its own temporary database with all migrations applied and drops it
  afterwards, instead of truncating tables of `POSTGRES_DB`; `pgtest.Truncate` is removed and integration tests may
  run in parallel.
- CI: the migrations check in `check` also fails on a changed, deleted or renamed merged migration
  (`git diff --no-renames --name-status`); `make test-integration` runs verbose (`-v`, streamed through `tee`,
  with `HOST_DB_ENV`) and fails if a test is skipped with `INTEGRATION=1` or no integration test passed; the rule
  is documented in `internal/pgtest`.
- Agent runs: a history ending with an assistant message and no new input is `ErrInvalidRunData` (no accidental
  prefill); `ErrIterationLimit` returns the partial result (history, tokens) like `ErrMaxTokens`, and `agent-run`
  marks a partial answer with its reason; a listed skill in a `_` directory reports that such directories are skipped.
- README: how to try the LLM layer with a copy of `agents/_example` in `agents/test` (ignored by git).
- Migration file naming in CODE_STYLE.md: `NNN_description.up.sql` + `NNN_description.down.sql`.
- `/readyz` dependencies are registered in `internal/readiness`; providers no longer import `internal/health`.
- docker compose builds the app image once (in `migrate`); `app` reuses it.
- `make run` reads `.env.local` after `.env` to run the app on the host (see README).
- CI: `check` requires the branch to contain the current main; `tidy` also commits to `fix/**` and `refactoring/**`
  and fails with a ready-to-run command if it cannot dispatch CI on the new commit; `compose-smoke` checks that
  migrate up/down/up ends with `dirty: false`.

### Removed

- Dead code after the product editor (W3.2): what `reel` and the service never call. `internal/roughcut` keeps only the
  cut of the pieces of a reel and the threshold of speech (no rough cut plans, retakes, fillers, workouts, screen notes,
  transcript remapping; `ROUGHCUT_*` settings are gone); `internal/subtitles` keeps only the explicit texts of
  `reel render` (no product subtitles, orthography, censoring, phrase grouping, accents, handle and end card);
  `internal/providers/ffmpeg` loses the separate rough cut render and the jump-cut zoom; `internal/editjob` is gone
  (the top line check is in `internal/subtitles`). `SUBTITLES_STYLE_FILE` and `assets/subtitles/style*.yaml` are
  removed: `reel render` always draws the trainer's style (it only warned about the variable before). The search of the
  trainer's corrections in the knowledge base is removed (they are still saved). The rough cut and product subtitle
  ffmpeg tests and render benchmarks left CI with the code they checked.

- The product editor (W3.1): the reels are edited by the Claude Code agents (`/reel`) until their workflow comes to
  the product. Removed the media worker (`cmd/media-worker`, `internal/mediaworker`, the compose service
  `media-worker` and its volume), the app side of the editor (`agents/editor`, `internal/editor`, `internal/editplan`,
  `internal/media`), `make edit` (`cmd/edit-local`, `internal/editlocal`, `scripts/edit.sh`), the CLIs `roughcut` and
  `subtitles` (`make roughcut`, `make subtitles`, their binaries in the `media` image), the board and jobs of
  `internal/editjob` (only `CheckTopbar`/`CheckHandle` stay for `reel` and `subtitles`) and the variables `EDITOR_*`,
  `MEDIA_*`, `MEDIA_WORKER_*`, `REELS_HANDLE*`, `REELS_END_CARD`. `ROUGHCUT_*` are gone from `.env.dist` and
  `docs/SETUP.md`; `config.RoughCut` still reads them (it goes in W3.2). The team chat downloads no file now: a video
  (to any bot, with a caption or without), a text or a reply to the editor, a reply to the editor's message addressed
  to another bot and «Правки» under an old video draft get «Монтаж видео в чате сейчас на доработке — пока пришлите
  исходник Виктору напрямую.»; a task of the editor queued before the update fails at once with the same text
  (`teamchat.EditorRoute`). `/help` and the greetings of «Исходники» and «Продакшн» say so. The editor's bot, the
  tables of the tasks and the `media` image stay. **After the deploy run `/onboard`** in the group: it updates the
  pinned greetings of «Исходники» and «Продакшн».

- `knowledge.RunSearchTool`, `knowledge.SearchTool` and the `knowledge.SearchTool*` constants: the agent tool is
  `kbtool.SearchTool`; `knowledge.FormatSearchResults` stays for `kb search`.

### Fixed

- The hook and the topic of `reel render` (W2.3): the width of a line of Fira Sans Extra Condensed ExtraBold is
  estimated as libass draws it (the sum of its advances; the ×0.82 of W2.2 was measured on a line already made smaller),
  so a topic of two lines of about 19 characters stays in two lines within 90 % of the width at about 82 % of its size
  instead of being wrapped by libass into a third line; no line of the hook or the topic is ever wrapped (`\q2`). A
  subtitle shown with the hook or the topic for less than 0.25 s stands at its own place (`under_hook` empty) and does
  not make the hook or the topic smaller — no jump of 200 px to the next subtitle; the text of the hook or the topic
  ends when such a subtitle starts, so they never overlap (`timeline.json` has the real end). A pause inside the teaser is counted
  from the loud speech, its quiet endings included, and compressed to a breath, so the teaser is not stretched.

- Pauses and joints of `reel render` on a clean source (W1.6): the threshold of speech of `reel render` and
  `reel measure` is at least 21 dB under the loud speech (it was 40 % of the way from the room to the speech, 37 dB
  under it on the first live run), so breaths and the room between the phrases are silence for both, while the quiet
  ending of a word (a fricative, a decay) is kept up to 0.15 s and not counted in a pause; `levels.json` gives this
  threshold and the old one as `ending`. A piece ends 0.06–0.1 s after the sound of its last word, not at the end of a
  word the recognition stretched into the silence (up to 0.7 s of silence at a joint before; the last part of the
  reel keeps 0.15 s of the decay after the sound of its last phrase), and starts before the
  sound of its first word, never in the middle of the breath before it; every silence inside a piece longer than
  0.3 s is pressed to 0.15 s, also one inside a word the recognition stretched over a pause (pauses of 0.7–0.9 s were
  left); a click or a breath outside the words does not break a silence for `reel render`, as for `reel measure`, and
  a word said under the threshold stays with the silence on each side pressed. `reel render` warns about the words
  heard within 3 dB of the threshold; `reel measure` counts a quiet start of a word as its sound. On the first live run the pauses over 0.5 s went from 9 to none and the reel from 58.6 to about 52 s. A
  subtitle with a hyphenated word the recognition split in two (both parts matched by the letters) or joined is
  revealed word by word, not evenly; words that do not match by the letters are revealed evenly. `/reel` and `/reel-fix` choose the best round without the findings
  `[render]`: a round with only the program's findings wins over one with an editing one.
- The trainer's subtitles, polish (T3.31): the question under a section heading at a joint of the cut is shown 0.2 s
  after the joint even when the speech recognition starts its first word later (it was up to 0.36 s after the voice
  under the second heading), unless the reading of the heading is said before it; a word the recognition capitalized
  right after a removed take («…этот ролик | Разбираю…») starts a sentence and gets a small letter (not at a pause
  pressed to a breath, not after a preposition and not a word in Latin letters: those are names); neither a line nor a
  subtitle ends on «и я», «а мы», «но они» when the sentence goes on; «если честно» and «честно говоря» at the end of a
  sentence get their comma, «кстати» and «честно говоря» at its start too (a conditional «если честно ответите», the
  adverb «очень кстати» and the middle of a sentence stay as they are); a word with a comma is no longer left alone on
  a line («считаете, / домашние тренировки не для вас?») when the other line takes it.
- A screen note whose start falls into a cut piece moves to the next kept piece when it starts within 0.6 s (the cut
  by the sound starts a kept word up to 0.4 s after Whisper's start; a section heading within 3 s: its reading is
  cut), instead of being lost: a section plate set 0.11 s before the kept question disappeared from the reel. The app
  checks the notes with the reach shortened by 0.6 s and refuses a section closer than the margin + 0.6 s to another note, so the
  model moves such a note rather than the worker dropping it (T3.22).
- The line about the cleaning says what it cuts: «Почистил ролик — неудачные дубли, подготовка к съёмке и лишние
  вставки: N фрагментов (X с).» when it cut a phrase said again, «Почистил ролик — подготовка к съёмке и лишние
  вставки: …» otherwise; the header names the failed takes only then (or when a disputed repeat was cut). The spoken
  section headings cut with their sections are not named in «Не вошло» (T3.22).
- No long pause at the joint of a removed piece when Whisper stretched the kept words far into its silence: the cut
  looks for their sound down to 0.08 s of each word, and the subtitles keep such a word (a hole of 1.3 s at a cut
  retake, T3.22).

- The media worker checks a running job on the board every 3 s apart from the lock refresh (T3.19c): Ctrl+C of
  `make edit` during the transcription stops Whisper within seconds (`job was forgotten while running, cancelled`)
  instead of letting it finish and dropping the result.
- `make edit` messages (T3.19c): a revision shows «Монтажёр решает правку» until its render is on the board, so a
  refused revision never says «воркер рендерит»; «всё уже скачано: для правки передайте REVISION» is printed without
  the technical cause under it; on macOS a missing or unreadable file under Desktop/Documents/Downloads hints at the
  access of the IDE terminal. README: the spend of a killed run is only in `llm_usage`; sources for an IDE terminal on
  macOS go to `./edits/src/`.

- Editor (T3.14): the media worker no longer edits the video of a task the app has given up. A job the app forgot
  (no worker running, a queue or running timeout, a failure) stays in the Redis stream; the worker now skips and acks an
  entry whose job is not on the board — no download, no Whisper call, no render, no result. A result and the start of a
  job are stored only while that very job (stage and creation time) is on the board, checked atomically with the write
  (`Board.Finish`, `Board.MarkStarted`, `editjob.ErrStale`): a job forgotten while it ran does not leave a result or a
  start for the retry submitted under the same ID, and the old entry of a resubmitted job is skipped while the new one
  runs once. A job forgotten or replaced while it runs (a timeout or the last attempt in the app, a new revision) is
  cancelled at the next lock heartbeat (ffmpeg and Whisper are killed with the context) instead of running to its
  timeout, and acked without a result. `EDITOR_QUEUE_TIMEOUT` + `EDITOR_JOB_TIMEOUT` must stay under 3.5 days, so a current job never outlives
  its record on the board.
- `decisions.log` of a first version without a caption no longer says «Решения монтажёра: 0» when the model decided:
  the model's reason is always logged, and the disputed repeats it left undecided are named.
- Transcription: a high Whisper `compression_ratio` alone no longer drops a segment, so counting reps and rhythmic cues
  are kept; such a segment is dropped only when it is also poorly decoded or over silence.
- ffmpeg errors tell the runner's own timeout (`FFMPEG_TIMEOUT`) from the caller's deadline or cancellation.
- PDF parsing runs in a child process (`kb extract-pdf`) with a timeout, `GOMEMLIMIT`, `RLIMIT_AS` on Linux,
  a 64 MB stack and limited output: a crash of the PDF library (stack overflow on a self-referencing object stream)
  or a memory blow-up fails only that file. Inflated content is budgeted at 1 MB per page (repeated references
  counted) and 16 MB per document. The child runs in its own process group (killed as a whole), exits by itself
  5 s after the timeout if orphaned, caches font decoders per font name and refuses ToUnicode maps of more than
  4096 entries (a PDF switching fonts 50,000 times or scanning a huge map no longer burns the whole timeout).
- `kb reembed` takes the ingest lock of the document and writes nothing if the document changed meanwhile.
- `pgtest`: the admin connection is closed when creating the test database fails; database names use a counter;
  test databases older than an hour, left by killed runs, are dropped (without `FORCE`: one in use is kept).
- `cmd/migrate` runs outside the fx lifecycle with no start timeout: a long migration is no longer killed midway
  (leaving the database dirty); SIGINT/SIGTERM stop it gracefully after the current migration.
