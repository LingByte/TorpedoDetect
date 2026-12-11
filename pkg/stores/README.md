# stores

TorpedoDetect 内置的统一对象存储抽象，支持本地文件系统与多家云厂商，全部在同一 Go 模块内：

`github.com/LingByte/TorpedoDetect/pkg/stores/...`

## 结构

```
pkg/stores/
├── stores.go   # Store 接口、错误
├── private.go  # 签名 URL / 直传
├── stats.go    # 用量统计类型
├── manager.go  # 通用 Manager
├── local/      # 本地磁盘
├── s3/         # AWS S3 / 兼容
├── oss/        # 阿里云 OSS
├── cos/        # 腾讯云 COS
├── minio/      # MinIO
├── kodo/       # 七牛 Kodo
├── tos/        # 火山引擎 TOS
├── obs/        # 华为云 OBS
└── ks3/        # 金山云 KS3
```

配置见 `configs` 的 `storage.driver`（`local` / `s3` / `oss` / `cos` / `minio` / `kodo` / `tos` / `obs` / `ks3` 等）。

## 示例（本地）

```go
import "github.com/LingByte/TorpedoDetect/pkg/stores/local"

s := local.New(local.Config{
    Root:       "uploads",
    NewDirPerm: 0755,
})
_ = s.Write("photos/cat.jpg", file)
```

## 示例（S3）

```go
import "github.com/LingByte/TorpedoDetect/pkg/stores/s3"

s := s3.New(s3.Config{
    Region:          "us-east-1",
    AccessKeyID:     "...",
    AccessKeySecret: "...",
    BucketName:      "my-bucket",
})
```
