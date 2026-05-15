# gpx-export-go

从 Garmin Connect 批量导出活动 FIT 文件的命令行工具；同时提供可在外部项目中引用的 **Go SDK**（包路径：`github.com/yangyang5214/gpx-export-go/pkg/garmin`）。

## 作为 SDK 引用

在 `go.mod` 中依赖本仓库后：

```go
import (
	"fmt"

	"github.com/yangyang5214/gpx-export-go/pkg/garmin"
)

client := garmin.NewClient("garmin.com") // 中国区使用 "garmin.cn"
oauth1, oauth2, err := garmin.Login(email, password, "garmin.com", func() string {
    // MFA 时返回验证码；若账号未开启 MFA，该回调不会被使用
    var code string
    _, _ = fmt.Scanln(&code)
    return code
})
if err != nil {
    return err
}
client.SetTokens(oauth1, oauth2)

ids, err := client.GetActivityIDList(2024, garmin.ActivityTypeCycling, 10)
if err != nil {
    return err
}
zipBytes, err := client.Download("/download-service/files/activity/" + ids[0])
if err != nil {
    return err
}
fit, err := garmin.ExtractFITFromActivityZIP(zipBytes)
// fit 为 .fit 二进制内容
_ = fit
```

可选：用 `garmin.LoadTokens` / `garmin.SaveTokens` 或 `client.Load` / `client.Dump` 读写与 CLI 相同格式的 token 目录。可用 `client.WithHTTPClient` 注入自定义 `http.Client`（超时、代理等）。

## 功能

- 支持 Garmin 国际服 (garmin.com) 和中国区 (garmin.cn)
- 支持 MFA 两步验证登录
- 本地缓存登录凭证，避免重复输入密码
- **活动列表按开始时间倒序（新 → 旧），默认仅导出最近的 50 条**（可用 `--limit` 调整）
- 按年份和活动类型（骑行、跑步、步行）过滤
- 增量下载，已下载的活动自动跳过
- 并发下载，大幅提升导出速度
- 密码可通过环境变量传入，避免命令行泄露

## 安装

```bash
go install github.com/yangyang5214/gpx-export-go/cmd/gpx-export-go@latest
```

## 使用

```bash
# 默认：导出最近 50 条（按时间新到旧；密码通过环境变量）
export GARMIN_PASSWORD=yourpassword
gpx-export-go garmin -u your@email.com

# 或直接使用命令行密码
gpx-export-go garmin -u your@email.com -p yourpassword

# 中国区账号
gpx-export-go garmin -u your@email.com -p yourpassword --is-cn

# 导出全部活动（仍按新到旧排序）
gpx-export-go garmin -u your@email.com -p yourpassword --limit 0

# 仅导出最近 100 条
gpx-export-go garmin -u your@email.com -p yourpassword --limit 100

# 仅导出 2024 年的骑行记录（在筛选结果内再应用条数上限，默认仍为 50）
gpx-export-go garmin -u your@email.com -p yourpassword --year 2024 --activity-type cycling

# 指定输出目录和并发数
gpx-export-go garmin -u your@email.com -p yourpassword --out ./my-activities --workers 10
```

## 选项

| 参数 | 简写 | 说明 | 默认值 |
|------|------|------|--------|
| `--user` | `-u` | Garmin 账号邮箱（必填） | - |
| `--pwd` | `-p` | Garmin 账号密码（也可通过 `GARMIN_PASSWORD` 环境变量设置） | - |
| `--is-cn` |   | 中国区账号使用 garmin.cn | false |
| `--year` |    | 按年份过滤 | 0（全部） |
| `--activity-type` | | 活动类型：cycling, running, walking | 全部 |
| `--limit` |   | 最多导出条数；`0` 表示不限制 | 50 |
| `--out` |     | 输出目录 | garmin_export_out |
| `--workers` | | 并发下载数 | 5 |

## 许可

MIT
