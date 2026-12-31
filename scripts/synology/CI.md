## GitHub Actions 与手动部署

- 每天北京时间 09:23 检查上游最新的 v2 正式版。可在 Actions → Synology upstream 手动执行。已合入的版本、已有或已关闭的同版本 PR 会跳过。使用 **Create a merge commit** 保留上游祖先关系。自动 PR 的合并检查在对应的同步运行中查看，冲突需手动解决。
- 推送到 `myself_v2` 或向它提交 PR 会运行前端、平台、部署脚本和群晖相关测试，编译并校验 Linux amd64 安装包。手动运行 Synology CI and Release 只做验证。
- 发布时仅推送指向 `myself_v2` 历史中已验证提交的标签，格式为 `v2.X.Y-synology`，同版再次打包使用 `v2.X.Y-synology.1` 等数字后缀。普通上游标签不会触发发布。标签名同时写入 manifest，部署时由 manage.py 写入 1pctl。
- Release 含 tar.gz 和同名 .sha256。将两者放入空目录，执行 `sha256sum -c *.sha256` 并确认通过，执行 `tar -xzf *.tar.gz`。在群晖上按 [部署说明](README.md) 操作，解压目录即 `--package` 参数。工作流没有 NAS 凭据，不会连接或重启群晖。
