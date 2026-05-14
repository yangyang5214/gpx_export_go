# gpx-export-go

从 Garmin Connect 批量导出活动 FIT 文件的命令行工具。

## 功能

- 支持 Garmin 国际服 (garmin.com) 和中国区 (garmin.cn)
- 支持 MFA 两步验证登录
- 本地缓存登录凭证，避免重复输入密码
- 按年份和活动类型（骑行、跑步、步行）过滤
- 增量下载，已下载的活动自动跳过
- 并发下载，大幅提升导出速度
- 密码可通过环境变量传入，避免命令行泄露

## 安装

```bash
go install github.com/beer/gpx_export_go@latest
```

## 使用

```bash
# 导出全部活动（密码通过环境变量传入）
export GARMIN_PASSWORD=yourpassword
gpx_export_go -u your@email.com

# 或直接使用命令行参数
gpx_export_go -u your@email.com -p yourpassword

# 中国区账号
gpx_export_go -u your@email.com -p yourpassword --is-cn

# 仅导出 2024 年的骑行记录
gpx_export_go -u your@email.com -p yourpassword --year 2024 --activity-type cycling

# 指定输出目录和并发数
gpx_export_go -u your@email.com -p yourpassword --out ./my-activities --workers 10
```

## 选项

| 参数 | 简写 | 说明 | 默认值 |
|------|------|------|--------|
| `--user` | `-u` | Garmin 账号邮箱（必填） | - |
| `--pwd` | `-p` | Garmin 账号密码（也可通过 `GARMIN_PASSWORD` 环境变量设置） | - |
| `--is-cn` | | 中国区账号使用 garmin.cn | false |
| `--year` | | 按年份过滤 | 0（全部） |
| `--activity-type` | | 活动类型：cycling, running, walking | 全部 |
| `--out` | | 输出目录 | garmin_export_out |
| `--workers` | | 并发下载数 | 5 |

## 许可

MIT
