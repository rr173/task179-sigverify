# task179-sigverify · 阈值签名仪式转录一致性验证服务

密码学基础设施审计员导入多方签名仪式（threshold signature ceremony）的事件转录，
系统按轮次重放承诺（COMMIT）、确认（CONFIRM）、份额（SHARE）与聚合（AGGREGATE）事件，
验证参与方 ed25519 签名、负载哈希、引用链与轮次顺序，统计各轮有效确认是否达门限，
输出**可封存 / 待补充 / 失效**结论；有效仪式封存为不可变证明，
封存后的迟到事件只进入独立复核批次，不修改原证明。

## 业务闭环

1. **建规则**：审计员定义门限 t、参与方规模 n 与轮次序列（每轮最小确认数与允许事件类型）。
2. **登记参与方**：每个参与方绑定唯一 ed25519 公钥；状态 受邀 → 已确认/已退出/已撤销。
3. **建仪式**：仅已激活规则可创建实例，实例快照当时已确认参与方集合。
4. **导事件**：批量导入带签名的转录事件；相同负载哈希幂等跳过；导入后自动全量重放。
5. **重放验证**：签名、哈希自洽、链式引用、轮次范围/顺序、参与方资格逐项检查，
   同一参与方同轮不同承诺判为双重提交冲突。
6. **封存证明**：门限满足 → 生成默克尔根哈希 + 规则/参与方快照的不可变证明；
   封存后迟到事件 → 复核批次（审计语义）。

## 状态机

- 规则：`draft → active → superseded`
- 参与方：`invited → confirmed / exited / revoked`
- 事件：`pending → valid / duplicate / conflict / invalid`
- 仪式：`collecting → pending_supplement / sealable / invalid → sealed`

## 标准命令

```bash
CGO_ENABLED=0 GOTOOLCHAIN=local go build ./...
CGO_ENABLED=0 GOTOOLCHAIN=local go vet   ./...
CGO_ENABLED=0 GOTOOLCHAIN=local go test  ./...
go run ./cmd/sigverify --smoke-test        # 离线端到端自检（0 退出码）
go run ./cmd/sigverify --addr :8080 --db sigverify.db   # 启动服务
```

`--smoke-test` 契约：使用独立临时库执行完整闭环（建规则→登记参与方→激活→建仪式→
导入两轮事件→幂等重导入→封存证明→关闭重开恢复→迟到事件复核批次→双重提交冲突→
伪造签名拒绝→缺失确认待补充），全部通过后以 **0 退出码**结束。

## API 摘要（前缀 /api，共 27 个）

- 规则：`POST /api/rules`、`GET /api/rules`、`GET /api/rules/{id}`、
  `POST /api/rules/{id}/activate`、`POST /api/rules/{id}/supersede`
- 参与方：`POST /api/rules/{id}/parties`、`GET /api/parties?rule_id=`、
  `GET /api/parties/{id}`、`POST /api/parties/{id}/confirm|exit|revoke`
- 仪式：`POST /api/ceremonies`、`GET /api/ceremonies`、`GET /api/ceremonies/{id}`、
  `POST /api/ceremonies/{id}/events`、`GET /api/ceremonies/{id}/events`、
  `POST /api/ceremonies/{id}/replay`、`GET /api/ceremonies/{id}/missing`、
  `GET /api/ceremonies/{id}/conflicts`、`POST /api/ceremonies/{id}/seal`、
  `GET /api/ceremonies/{id}/proof`、`POST /api/ceremonies/{id}/recheck`、
  `GET /api/ceremonies/{id}/rechecks`
- 证明/复核/统计：`GET /api/proofs`、`GET /api/rechecks`、`GET /api/stats`

## 持久化

SQLite（`modernc.org/sqlite` 纯 Go 驱动，CGO 无关）。表：`rules`、`parties`、
`ceremonies`、`events`、`proofs`、`rechecks`。重启后从落盘恢复全部状态与证明；
同一负载哈希重复导入幂等；已封存仪式不因迟到事件变更原证明。

## 目录结构

```
cmd/sigverify/          入口（--addr / --db / --smoke-test）
internal/model/         实体与状态机、错误码
internal/store/         SQLite 持久化（建表迁移 + 各仓库）
internal/rule/          规则生命周期（创建/激活/替代）
internal/party/         参与方资格（登记/确认/退出/撤销）
internal/verify/        密码学验证（ed25519 验签、哈希、引用链）
internal/replay/        重放引擎（事件状态推导、门限判定、缺失/冲突定位）
internal/ceremony/      仪式生命周期（创建、导入、复核批次）
internal/proof/         封存证明（默克尔根、规则/参与方快照）
internal/service/       编排层
internal/httpapi/       HTTP 层
internal/smoke/         离线端到端自检
```

## 环境与版本锁

- Go 1.26.3（`GOTOOLCHAIN=local`）、`CGO_ENABLED=0`
- SQLite 3.46.1（`modernc.org/sqlite` v1.52.0，纯 Go，离线可构建）
- 版本锁见 `component-versions.json`
