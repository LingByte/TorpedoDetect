# scheduler

定时引擎：`cron` / `interval` / `at` / `once`，支持重启恢复、过期 skip|catch_up、`TriggerNow`、Enable/Disable。

持久化：
- `crawler_schedules` — 任务定义（`models.Schedule`），删除为硬删以便复用 `schedule_id`
- `crawler_schedule_runs` — 每次触发一条（`models.ScheduleRun`），含 `job_id` / status / error，可 `ListRuns`

要点：
- tick 到期触发并行 dispatch，避免单个 `AdmitBlock` 卡住其它任务
- `firing` claim 防止 tick 与 `TriggerNow` 双发
- once/at 用尽或 `MaxRuns` 耗尽后 `Enable` 返回 `ErrExhausted`（需 Remove 后重建）
- `TriggerNow` 对 Disabled → `ErrDisabled`，对耗尽 → `ErrExhausted`
- 触发时预分配 `job.ID`，保证 schedule_run ↔ crawler_jobs 可关联
