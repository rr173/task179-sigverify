# task179-sigverify 评测说明（BENZHI）

阈值签名仪式转录一致性验证服务：审计员导入多方签名仪式的事件转录，
系统按轮次重放承诺/确认/份额/聚合事件，验证 ed25519 签名、负载哈希、
引用链与轮次顺序，统计门限达成情况，输出可封存/待补充/失效结论；
门限满足后封存为不可变证明，迟到事件仅入复核批次。

## 评测命令（必须真成功，禁止掩盖失败）

```bash
CGO_ENABLED=0 GOTOOLCHAIN=local go build ./...
CGO_ENABLED=0 GOTOOLCHAIN=local go vet   ./...
CGO_ENABLED=0 GOTOOLCHAIN=local go test  ./...
go run ./cmd/sigverify --smoke-test
```

`--smoke-test` 契约：不启动长驻服务，使用独立临时库执行端到端自检
（建规则→登记参与方→确认门限→激活→建仪式→导入两轮事件→幂等重导入→
封存证明→关闭重开恢复→迟到事件复核批次→双重提交冲突→伪造签名拒绝→
缺失确认待补充），全部通过后以 **0 退出码**结束。

## Docker 双架构验证

```bash
bash build_benzhi_docker.sh my-project linux/amd64
docker run --rm --platform linux/amd64 my-project --smoke-test
bash build_benzhi_docker.sh my-project linux/arm64
docker run --rm --platform linux/arm64 my-project --smoke-test
```

镜像内入口 `/sigverify`，默认 `CMD ["--smoke-test"]`（只传 flag，不追加路径参数）。

## 环境与版本锁

- Go 1.26.3（`GOTOOLCHAIN=local`）、`CGO_ENABLED=0`
- SQLite 3.46.1（`modernc.org/sqlite` v1.52.0，纯 Go，离线可构建）
- 版本锁见 `component-versions.json`

## API 摘要（前缀 /api，共 27 个）

- 规则：创建/列表/详情/激活/替代
- 参与方：登记/列表/详情/确认/退出/撤销
- 仪式：创建/列表/详情/导入事件/事件列表/重放/缺失项/冲突证据/封存/证明/复核批次
- 证明/复核/统计：证明列表/复核列表/汇总统计

## 目录结构

```
cmd/sigverify/          入口（--addr / --db / --smoke-test）
internal/model/         实体与状态机、错误码
internal/store/         SQLite 持久化（建表迁移 + 各仓库）
internal/rule/          规则生命周期
internal/party/         参与方资格
internal/verify/        密码学验证（ed25519 验签、哈希、引用链）
internal/replay/        重放引擎（状态推导、门限判定、缺失/冲突）
internal/ceremony/      仪式生命周期（创建、导入、复核批次）
internal/proof/         封存证明（默克尔根、快照）
internal/service/       编排层
internal/httpapi/       HTTP 层
internal/smoke/         离线端到端自检
```
