# flick-server：刷词的登录和同步后端

一个 Go 程序加一个 SQLite 文件，没有 MySQL、Redis 或容器。空闲时内存几十 MB，一台 4GB 的 VPS 足够撑几千个活跃用户。

## 省钱的设计

- **本地优先**：学习数据仍在手机上，App 不联网也能用。同步只传变化过的记录，一次复习通常只有几百字节，传输时再经 gzip 或 zstd 压缩。
- **服务器不管业务**：服务器只存“集合 + 键 → JSON 值 + 时间戳”，冲突时较新的时间戳赢。卡片进度、设置、复习记录怎么映射由 App 决定，以后加功能一般不用改服务器。
- **词库不走服务器**：Anki 牌组和媒体文件很大，应放 GitHub Releases 或 Cloudflare R2 等免费 CDN。服务器只同步进度。
- **不存密码**：登录用邮箱验证码和 Google，泄露风险和客服成本都更低。
- **邮件有上限**：`FLICK_MAIL_DAILY_LIMIT` 默认每天 90 封，低于 Resend 免费额度（每天 100 封，每月 3000 封）。被人刷接口也不会产生账单，超出后邮箱登录当天暂停，Google 登录不受影响。
- **Cloudflare 挡在前面**（免费）：隐藏真实 IP，吸收攻击流量。

## 接口

除登录接口外，请求都带 `Authorization: Bearer <token>`。会话令牌 180 天有效，期间有使用就自动续期。服务器只存令牌的哈希，可以随时退出登录或吊销。

| 接口 | 说明 |
| --- | --- |
| `POST /v1/auth/email/start` `{"email"}` | 发送 6 位验证码，10 分钟有效，60 秒后才能重发 |
| `POST /v1/auth/email/verify` `{"email","code","device"}` | 返回 `{"token","account"}`，首次登录自动注册 |
| `POST /v1/auth/google` `{"id_token","device"}` | 手机端 Google 登录拿到的 ID token。同一个已验证邮箱会并入原账号 |
| `GET /v1/me` | 当前账号 |
| `POST /v1/auth/logout` | 注销这台设备 |
| `DELETE /v1/me` | 删除账号和全部云端数据（Google Play 要求提供） |
| `POST /v1/sync` | 见下文 |
| `GET /healthz` | 健康检查 |

防滥用：验证码只存 HMAC，每个验证码最多试 5 次，每个邮箱每天最多 6 次验证码，每个 IP 每小时最多 10 次，同步每个用户每小时最多 120 次，每个用户默认最多 30 万条记录。

### 同步

```json
POST /v1/sync
{"cursor": 0, "changes": [
  {"collection": "card", "key": "<note guid>:<ord>", "value": {...}, "updated_at": 1764518400000},
  {"collection": "setting", "key": "theme", "deleted": true, "updated_at": 1764518400000}
]}
→ {"cursor": 42, "more": false, "changes": [{"collection": ..., "key": ..., "value": ..., "updated_at": ..., "seq": 41}]}
```

- 一次请求同时完成推送和拉取。App 先推送本地的改动，再应用返回的 `changes`，然后保存新的 `cursor`。`more` 为 true 时继续用新的 cursor 请求。
- 每个键保留 `updated_at`（毫秒）最大的版本。推送中输掉的改动和时钟超前太多的改动，会把服务器版本带回来，保证两端最终一致。
- 删除以墓碑形式保存（`deleted: true`），其他设备也会收到删除。
- 返回 409 `reset` 表示服务器数据比设备旧（比如从备份恢复过），设备应把 cursor 置 0，并重新推送全部记录。
- 可以用 `Content-Encoding: gzip` 压缩请求体，单次最多 1000 条改动，单条值最大 64KB。

App 端建议的映射（等词库页的 PR 合并后再做）：卡片进度按 `note GUID:模板序号` 作键，不用本地自增 ID，因为同一牌组在两台手机上导入后 ID 不同。复习记录按随机 ID 只增不改，用于在新设备上重新拟合 FSRS 参数。设置按名称作键。

## 部署

以下操作都由你本人执行，脚本不会读取或保存你的 root 密码。

1. **先改密码**：在 RackNerd 的 ctrl 面板改掉 root 密码和面板密码，并给账号开启两步验证。
2. **准备 SSH 密钥**（在你自己的电脑上）：`ssh-keygen -t ed25519`，公钥是 `~/.ssh/id_ed25519.pub`。
3. **系统**：在 ctrl 面板把系统重装为 Debian 12 或 Ubuntu 24.04。
4. **初始化服务器**：用 root 登录后运行：
   ```sh
   curl -fsSLO https://raw.githubusercontent.com/yuhangf2333/flick/main/server/deploy/setup.sh
   less setup.sh   # 先看一遍
   ADMIN_USER=yuhang DOMAIN=api.你的域名 SSH_PUBKEY="ssh-ed25519 AAAA…" bash setup.sh
   ```
   脚本会做这些事：新建带 sudo 的普通用户，SSH 只允许密钥登录并禁用 root；防火墙只开放 22、80、443；安装 fail2ban；开启自动安全更新；安装 Caddy（自动申请 HTTPS 证书）；用沙箱化的 systemd 服务以独立的无权限用户运行；每天自动备份数据库。
   **关闭 root 会话前**，先在新终端确认 `ssh yuhang@服务器IP` 能登录。万一被锁在外面，可以用 ctrl 面板里的 VNC 控制台进入。
5. **域名**：在 Cloudflare 把 `api.你的域名` 指向服务器 IP，开启代理（橙色云朵），SSL 模式选 Full (strict)。确认正常后，可以用 `CLOUDFLARE_ONLY=1` 重新运行脚本，只允许 Cloudflare 访问 80 和 443 端口。
6. **邮件**：在 Resend 注册并验证你的域名，把 API key 填进 `/etc/flick/flick.env` 的 `RESEND_API_KEY`。
7. **Google 登录**：在 Google Cloud Console 新建 OAuth 客户端。需要一个 Web 客户端，再加一个用 APK 签名 SHA-1 创建的 Android 客户端。把 **Web 客户端 ID** 填进 `GOOGLE_CLIENT_IDS`（可以填多个，用逗号分隔）。
8. **发布**：在你的电脑上运行 `server/deploy/deploy.sh yuhang@服务器IP`。之后每次更新都执行这一步。
9. **异地备份（可选）**：数据库每天备份到 `/var/backups/flick`，保留 14 份。要再传一份到 Cloudflare R2（10GB 内免费），把 rclone 配置写进 `/etc/flick/rclone.conf`，再把 `FLICK_BACKUP_REMOTE` 设为例如 `r2:flick-backups`。

## 本地开发

```sh
cd server
FLICK_SECRET=$(openssl rand -hex 32) FLICK_DEV_MAIL=1 go run .   # 验证码打印在日志里
go test ./...
```
