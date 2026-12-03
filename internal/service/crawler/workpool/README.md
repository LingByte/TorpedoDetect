# workpool

工作池：策略 / 状态 / 暂停继续 / 位次 / 日志 / 协程池。

持久化：**`*gorm.DB` + `crawler/models` 实体方法**，无 Store 接口。

```go
wp := workpool.NewWorkPool(opts, db, handler) // db 可为 nil
```
