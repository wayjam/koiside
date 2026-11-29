# KoiSide Server 部署与续签

KoiSide Server 接收桌面端同步的 Apple 开发者会话，并为已安装的 App 更新描述文件。续签通过宿主机的 `usbmuxd` 连接 iPhone，无需重新签名或上传 IPA。Apple 密码、App Store 会话、签名私钥和设备配对文件不随会话同步。

## 选择部署方式

| 方式 | Apple 开发者会话 | iPhone 连接 |
| --- | --- | --- |
| macOS 原生进程 | 从桌面同步，或由同一 macOS 用户读取本机钥匙串 | USB，或 macOS `usbmuxd` 已发现的 Wi‑Fi 设备 |
| Linux Docker 宿主机 | 从桌面同步 | 使用宿主机已有的 `usbmuxd` 套接字和配对记录。普通 Linux `usbmuxd` 通常发现的是 USB 设备 |

已在 macOS 上验证桌面同步和断开 USB 后的 Wi‑Fi 续签。Server 优先使用 USB。当前镜像只运行 KoiSide Server，直接 RPPairing、直连 `62078` 以及 Linux/NAS 上的 Wi‑Fi 发现尚未实现。Mac 上测试 Wi‑Fi 续签时，使用原生进程，确保手机已信任 Mac 且在拔掉 USB 后仍可通过 `usbmuxd` 访问。

## 准备会话库与安装记录

- 在桌面 KoiSide 中登录用于签发目标 App 的 **Apple 开发者账号**。
- 在桌面 **设置 → 文件位置** 找到本地数据目录，将其中的 `installed_records.json` 复制到服务端可写目录。续签按安装后的 Bundle ID 查找记录，并核对 iPhone 上的签名团队。通过其他工具安装的 App 可能缺少对应记录。
- 为服务端准备证书和私钥 PEM。证书需与桌面填写的 HTTPS 主机名匹配，并受 macOS 信任。使用私有 CA 时，将对应的 CA 证书加入桌面的信任链。Server 自身需能访问 Apple 和桌面所选的 Anisette 服务。
- 独立生成 `KOISIDE_SERVER_TOKEN` 和 `KOISIDE_SERVER_SESSION_KEY`，各运行一次 `openssl rand -hex 32`。后者是 32 字节加密密钥的十六进制表示。重启服务时必须使用原密钥，密钥和加密会话文件应分开保管。

## macOS 原生部署

从仓库根目录构建 Server。将二进制复制到仓库以外的部署目录，从该目录用准备好的证书、密钥、安装记录和已设置的环境变量启动服务。

```sh
go build -trimpath -o ./bin/koiside-server ./cmd/koiside-server
```

```sh
mkdir -p ./state
./koiside-server -addr 127.0.0.1:8443 \
  -tls-cert ./tls/cert.pem -tls-key ./tls/key.pem \
  -session-vault ./state/developer-session.enc \
  -records ./state/installed_records.json
```

桌面与 Server 在同一台 Mac 上时，地址可用 `https://localhost:8443`，证书需覆盖 `localhost`。桌面与 Server 分开部署时，让 Server 监听可达的 LAN 地址，并使用与证书匹配的域名。

同一台 Mac 也可直接复用钥匙串。由桌面登录用户运行 `./koiside-server -records ./state/installed_records.json` 即可，默认监听 `127.0.0.1:8080`。此模式适用于本机 API 调用。配置 `-session-vault` 后，续签使用同步到库中的会话。

## Docker 部署

通过仓库的 Release 流程发布的版本会生成 `ghcr.io/wayjam/koiside-server:<release-tag>`，支持 `linux/amd64` 和 `linux/arm64`。使用具体的 GitHub Release 标签，包括开头的 `v`。如果 GHCR 软件包是私有的，先登录有读取权限的账户。

```sh
TAG=vX.Y.Z # 替换为已发布镜像的 Release 标签
docker pull "ghcr.io/wayjam/koiside-server:$TAG"
```

从源码构建时，在仓库根目录运行 `docker build -t koiside-server:local .`。以下示例使用本地构建的镜像，如需使用发布镜像，替换最后一行的镜像名。

在 Linux 宿主机上，先确认 iPhone 已配对，并能被宿主机的 `usbmuxd` 发现。在仓库以外的部署目录准备 `./state/installed_records.json` 和 `./tls/{cert,key}.pem`，其中 `state` 目录需要能写入。镜像以 UID/GID `65532:65532` 运行。请为该 UID/GID 授予所需的读写权限，并限制私钥的访问。宿主机套接字需要允许容器用户连接。如果该套接字按组授权，可通过 `--group-add` 指定宿主机的数字 GID。

将两个已生成的密钥分别以 `KOISIDE_SERVER_TOKEN=…` 和 `KOISIDE_SERVER_SESSION_KEY=…` 的形式写入权限为 `0600` 的 `server.env`。然后启动容器。

```sh
docker run -d --name koiside-server --restart unless-stopped \
  --publish 8443:8080 \
  --env-file ./server.env \
  --env KOISIDE_SERVER_TLS_CERT=/tls/cert.pem \
  --env KOISIDE_SERVER_TLS_KEY=/tls/key.pem \
  --env KOISIDE_SERVER_SESSION_VAULT=/state/developer-session.enc \
  --env KOISIDE_SERVER_RECORDS=/state/installed_records.json \
  --mount "type=bind,src=$PWD/state,dst=/state" \
  --mount "type=bind,src=$PWD/tls,dst=/tls,readonly" \
  --mount type=bind,src=/var/run/usbmuxd,dst=/var/run/usbmuxd,readonly \
  koiside-server:local
```

镜像在容器内监听 `0.0.0.0:8080`。上述命令将 HTTPS 暴露到宿主机的 `8443` 端口。用防火墙或监听地址限制可信网络的访问。`/state` 应持久挂载，以便容器重建后继续使用加密会话和安装记录。Docker Desktop 的 Linux 虚拟机无法直接使用 macOS 的系统 `usbmuxd` 套接字时，请改用 macOS 原生部署。

## 同步桌面会话

1. 打开桌面 KoiSide 的 **设置 → KoiSide 服务端**。
2. 填写 HTTPS 地址和令牌，点击 **连接**。确认桌面显示可以同步。
3. 点击 **同步开发者会话**。服务端向 Apple 验证会话，再用 AES-256-GCM 加密保存。页面会显示服务端已保存开发者会话。

会话失效后，在桌面重新登录并再次同步。要移除服务端副本，停止服务并删除配置的会话库文件。

## 触发续签

`GET /healthz` 用于健康检查，无需令牌。`GET /api/v1/auth/developer` 需要 HTTPS 和 Bearer 令牌，返回 `sync_enabled` 和 `session_stored`。`session_stored` 表示库中已有会话，Apple 会在续签时重新验证其有效性。

设置 `SERVER_URL` 和 `KOISIDE_SERVER_TOKEN`，用设备 UDID 与安装记录里的 `installed_id` 触发续签。使用私有 CA 时，通过 `curl --cacert /path/to/ca.pem` 指定 CA 证书。

```sh
curl -fsS "$SERVER_URL/healthz"
curl -fsS -H "Authorization: Bearer $KOISIDE_SERVER_TOKEN" \
  "$SERVER_URL/api/v1/auth/developer"
curl --fail-with-body -sS -X POST \
  -H "Authorization: Bearer $KOISIDE_SERVER_TOKEN" \
  "$SERVER_URL/api/v1/devices/$DEVICE_UDID/apps/$INSTALLED_BUNDLE_ID/renew"
```

成功时返回 `200`、`ProfilesCount` 和 `ProfileExpiry`。如果返回 `404`，按响应文字检查安装记录或设备可达性。`409` 表示另一个开发者账号操作正在运行，或手机上的 App 与安装记录不匹配。`503` 表示 Server 尚无可用账号配置或安装记录存储。`502` 可结合服务端日志检查 Apple 会话、签名证书、App ID 或设备通信。

## 镜像发布流程

推送 `v*.*.*` 标签，或手动运行仓库的 **Release** workflow。GitHub Release 发布成功后，同一 workflow 从对应提交构建并推送同版本镜像。预发布版本也有自己的精确标签。普通分支提交和 PR 不发布镜像。
