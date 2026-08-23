// Package smoke 提供离线端到端自检（--smoke-test 契约）：
// 使用独立临时数据库执行完整业务闭环，验证重启恢复与幂等，
// 全部通过后以 0 退出码结束。
package smoke

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"

	"task179-sigverify/internal/model"
	"task179-sigverify/internal/service"
	"task179-sigverify/internal/store"
	"task179-sigverify/internal/verify"
)

// Run 执行端到端自检。dbPath 为空时使用临时文件（重启恢复验证用）。
func Run(dbPath string) error {
	ctx := context.Background()

	// 独立临时数据库（保持真实文件，验证关闭重开恢复）。
	if dbPath == "" {
		tmp, err := os.MkdirTemp("", "sigverify-smoke-*")
		if err != nil {
			return fmt.Errorf("创建临时目录: %w", err)
		}
		defer os.RemoveAll(tmp)
		dbPath = filepath.Join(tmp, "smoke.db")
	}

	// 生成三对参与方密钥。
	type keyPair struct {
		id  string
		pub string
		pri ed25519.PrivateKey
	}
	mk := func() keyPair {
		pub, pri, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			panic(err)
		}
		return keyPair{pub: hex.EncodeToString(pub), pri: pri}
	}
	alice, bob, carol := mk(), mk(), mk()

	// ---- 阶段 1：建库并完整闭环 ----
	st, err := store.Open(dbPath)
	if err != nil {
		return fmt.Errorf("打开数据库: %w", err)
	}
	app := service.New(st)

	// 1.1 创建规则：t=2, n=3，两轮（承诺/确认 → 份额/聚合）。
	rule, err := app.CreateRule(ctx, "thresh-sig-demo", "三方门限签名演示规则", 2, 3, []model.RoundSpec{
		{Number: 1, MinConfirm: 2, Kinds: []string{string(model.KindCommit), string(model.KindConfirm)}},
		{Number: 2, MinConfirm: 2, Kinds: []string{string(model.KindShare), string(model.KindAggregate)}},
	})
	if err != nil {
		return fmt.Errorf("创建规则: %w", err)
	}
	if rule.Status != model.RuleDraft {
		return fmt.Errorf("新规则状态应为 draft，实际 %s", rule.Status)
	}

	// 1.2 登记参与方。
	parties := []keyPair{}
	for _, kp := range []keyPair{alice, bob, carol} {
		p, err := app.RegisterParty(ctx, rule.ID, "party-"+kp.pub[:8], kp.pub)
		if err != nil {
			return fmt.Errorf("登记参与方: %w", err)
		}
		kp.id = p.ID
		parties = append(parties, kp)
	}

	// 1.3 确认 1 人（阈值 2）时激活应失败；补齐后成功。
	_, err = app.ConfirmParty(ctx, parties[0].id)
	if err != nil {
		return fmt.Errorf("确认参与方1: %w", err)
	}
	if _, err := app.ActivateRule(ctx, rule.ID); err == nil {
		return fmt.Errorf("已确认数(1) < 阈值(2)，激活应失败")
	}
	_, err = app.ConfirmParty(ctx, parties[1].id)
	if err != nil {
		return fmt.Errorf("确认参与方2: %w", err)
	}
	_, err = app.ConfirmParty(ctx, parties[2].id)
	if err != nil {
		return fmt.Errorf("确认参与方3: %w", err)
	}
	activated, err := app.ActivateRule(ctx, rule.ID)
	if err != nil {
		return fmt.Errorf("激活规则: %w", err)
	}
	if activated.Status != model.RuleActive {
		return fmt.Errorf("激活后状态应为 active，实际 %s", activated.Status)
	}

	// 1.4 创建仪式实例。
	cer, err := app.CreateCeremony(ctx, rule.ID)
	if err != nil {
		return fmt.Errorf("创建仪式: %w", err)
	}
	if cer.Status != model.CeremonyCollecting {
		return fmt.Errorf("新仪式状态应为 collecting，实际 %s", cer.Status)
	}
	if len(cer.PartyIDs) != 3 {
		return fmt.Errorf("仪式应快照 3 个已确认参与方，实际 %d", len(cer.PartyIDs))
	}

	// 1.5 构造并导入事件：轮次1 承诺+确认（链式哈希）。
	type evt struct {
		round  int
		kind   model.EventKind
		kp     keyPair
		payload string
		prev   string
	}
	buildInput := func(e evt) model.EventInput {
		sig := ed25519.Sign(e.kp.pri, []byte(e.payload))
		return model.EventInput{
			Round:     e.round,
			Kind:      e.kind,
			PartyID:   e.kp.id,
			Payload:   e.payload,
			Signature: hex.EncodeToString(sig),
			PrevHash:  e.prev,
		}
	}
	var events []model.EventInput
	lastHash := ""
	appendEv := func(round int, kind model.EventKind, kp keyPair, payload string) {
		in := buildInput(evt{round: round, kind: kind, kp: kp, payload: payload, prev: lastHash})
		lastHash = verify.HashPayload(payload)
		events = append(events, in)
	}
	appendEv(1, model.KindCommit, parties[0], "round1-commit-alice")
	appendEv(1, model.KindCommit, parties[1], "round1-commit-bob")
	appendEv(1, model.KindConfirm, parties[0], "round1-confirm-alice")
	appendEv(1, model.KindConfirm, parties[1], "round1-confirm-bob")
	appendEv(2, model.KindShare, parties[0], "round2-share-alice")
	appendEv(2, model.KindShare, parties[1], "round2-share-bob")
	appendEv(2, model.KindAggregate, parties[0], "round2-aggregate-alice")
	appendEv(2, model.KindAggregate, parties[1], "round2-aggregate-bob")

	res, err := app.ImportEvents(ctx, cer.ID, events)
	if err != nil {
		return fmt.Errorf("导入事件: %w", err)
	}
	if res.Status != model.CeremonySealable {
		return fmt.Errorf("两轮门限均满足应可封存，实际 %s（缺失轮次 %v）", res.Status, res.MissingRounds)
	}
	if res.ValidCount != 8 {
		return fmt.Errorf("应有 8 个有效事件，实际 %d", res.ValidCount)
	}

	// 1.6 幂等：重复导入同一事件不增加有效数。
	res2, err := app.ImportEvents(ctx, cer.ID, events[:2])
	if err != nil {
		return fmt.Errorf("重复导入: %w", err)
	}
	if res2.ValidCount != 8 {
		return fmt.Errorf("重复导入后有效数应保持 8，实际 %d", res2.ValidCount)
	}

	// 1.7 封存证明。
	proof, err := app.Seal(ctx, cer.ID)
	if err != nil {
		return fmt.Errorf("封存: %w", err)
	}
	if proof.RootHash == "" {
		return fmt.Errorf("证明根哈希为空")
	}
	sealed, err := app.GetCeremony(ctx, cer.ID)
	if err != nil {
		return fmt.Errorf("查询仪式: %w", err)
	}
	if sealed.Status != model.CeremonySealed {
		return fmt.Errorf("封存后状态应为 sealed，实际 %s", sealed.Status)
	}
	_ = st.Close()

	// ---- 阶段 2：重启恢复 ----
	st2, err := store.Open(dbPath)
	if err != nil {
		return fmt.Errorf("重启打开数据库: %w", err)
	}
	defer st2.Close()
	app2 := service.New(st2)

	restored, err := app2.GetCeremony(ctx, cer.ID)
	if err != nil {
		return fmt.Errorf("重启后查询仪式: %w", err)
	}
	if restored.Status != model.CeremonySealed {
		return fmt.Errorf("重启后状态应恢复 sealed，实际 %s", restored.Status)
	}
	restoredProof, err := app2.GetProof(ctx, cer.ID)
	if err != nil {
		return fmt.Errorf("重启后查询证明: %w", err)
	}
	if restoredProof.RootHash != proof.RootHash {
		return fmt.Errorf("重启后证明根哈希不一致")
	}
	restoredEvents, err := app2.ListEvents(ctx, cer.ID)
	if err != nil {
		return fmt.Errorf("重启后查询事件: %w", err)
	}
	if len(restoredEvents) != 8 {
		return fmt.Errorf("重启后事件数应恢复 8，实际 %d", len(restoredEvents))
	}

	// ---- 阶段 3：迟到事件 → 复核批次（不改变原证明） ----
	late := buildInput(evt{round: 2, kind: model.KindAggregate, kp: parties[2],
		payload: "round2-aggregate-carol-late", prev: restoredEvents[len(restoredEvents)-1].PayloadHash})
	batch, err := app2.LateEventRecheck(ctx, cer.ID, "迟到聚合事件", []model.EventInput{late})
	if err != nil {
		return fmt.Errorf("迟到事件复核: %w", err)
	}
	if batch.EventCount != 1 {
		return fmt.Errorf("复核批次应有 1 个事件，实际 %d", batch.EventCount)
	}
	// 原证明不可变。
	afterProof, err := app2.GetProof(ctx, cer.ID)
	if err != nil {
		return fmt.Errorf("复核后查询证明: %w", err)
	}
	if afterProof.EventCount != 8 {
		return fmt.Errorf("迟到事件不得修改原证明，证明事件数应保持 8，实际 %d", afterProof.EventCount)
	}

	// ---- 阶段 4：冲突场景（新仪式，双重提交） ----
	cer2, err := app2.CreateCeremony(ctx, rule.ID)
	if err != nil {
		return fmt.Errorf("创建仪式2: %w", err)
	}
	first := buildInput(evt{round: 1, kind: model.KindCommit, kp: parties[0], payload: "c2-commit-alice", prev: ""})
	second := buildInput(evt{round: 1, kind: model.KindCommit, kp: parties[0], payload: "c2-commit-alice-diff", prev: verify.HashPayload(first.Payload)})
	res3, err := app2.ImportEvents(ctx, cer2.ID, []model.EventInput{first, second})
	if err != nil {
		return fmt.Errorf("导入冲突事件: %w", err)
	}
	if res3.Status != model.CeremonyInvalid {
		return fmt.Errorf("双重提交应导致失效，实际 %s", res3.Status)
	}
	conflicts, err := app2.Conflicts(ctx, cer2.ID)
	if err != nil {
		return fmt.Errorf("查询冲突: %w", err)
	}
	if len(conflicts.Conflicts) != 1 {
		return fmt.Errorf("应有 1 组冲突，实际 %d", len(conflicts.Conflicts))
	}

	// ---- 阶段 5：签名伪造拒绝（新仪式，篡改签名） ----
	cer3, err := app2.CreateCeremony(ctx, rule.ID)
	if err != nil {
		return fmt.Errorf("创建仪式3: %w", err)
	}
	forged := model.EventInput{
		Round:     1,
		Kind:      model.KindCommit,
		PartyID:   parties[0].id,
		Payload:   "forged-payload",
		Signature: hex.EncodeToString(make([]byte, 64)), // 伪造签名
		PrevHash:  "",
	}
	res4, err := app2.ImportEvents(ctx, cer3.ID, []model.EventInput{forged})
	if err != nil {
		return fmt.Errorf("导入伪造事件: %w", err)
	}
	if res4.Status != model.CeremonyInvalid {
		return fmt.Errorf("伪造签名应导致失效，实际 %s", res4.Status)
	}

	// ---- 阶段 6：缺失确认 → 待补充 ----
	cer4, err := app2.CreateCeremony(ctx, rule.ID)
	if err != nil {
		return fmt.Errorf("创建仪式4: %w", err)
	}
	only := buildInput(evt{round: 1, kind: model.KindCommit, kp: parties[0], payload: "c4-commit-alice", prev: ""})
	res5, err := app2.ImportEvents(ctx, cer4.ID, []model.EventInput{only})
	if err != nil {
		return fmt.Errorf("导入不完整事件: %w", err)
	}
	if res5.Status != model.CeremonyPendingSupplement {
		return fmt.Errorf("确认不足应待补充，实际 %s", res5.Status)
	}
	missing, err := app2.Missing(ctx, cer4.ID)
	if err != nil {
		return fmt.Errorf("查询缺失项: %w", err)
	}
	if len(missing.Missing) == 0 {
		return fmt.Errorf("应有缺失轮次")
	}

	// 统计。
	stats, err := app2.ComputeStats(ctx)
	if err != nil {
		return fmt.Errorf("统计: %w", err)
	}
	if stats.Ceremonies["sealed"] < 1 || stats.Proofs < 1 {
		return fmt.Errorf("统计异常: %+v", stats)
	}

	// ---- 阶段 7：撤销参与方提交 → 仪式失效 ----
	cer5, err := app2.CreateCeremony(ctx, rule.ID)
	if err != nil {
		return fmt.Errorf("创建仪式5: %w", err)
	}
	// 撤销 alice（参与方0）后由其提交事件。
	if _, err := app2.RevokeParty(ctx, parties[0].id); err != nil {
		return fmt.Errorf("撤销参与方: %w", err)
	}
	revokedEvent := buildInput(evt{round: 1, kind: model.KindCommit, kp: parties[0],
		payload: "c5-commit-revoked-alice", prev: ""})
	res6, err := app2.ImportEvents(ctx, cer5.ID, []model.EventInput{revokedEvent})
	if err != nil {
		return fmt.Errorf("导入撤销参与方事件: %w", err)
	}
	if res6.Status != model.CeremonyInvalid {
		return fmt.Errorf("撤销参与方提交后仪式应失效，实际 %s", res6.Status)
	}
	if _, err := app2.Seal(ctx, cer5.ID); err == nil {
		return fmt.Errorf("失效仪式不应可封存")
	}

	fmt.Printf("smoke 自检通过：规则=%s 参与方=%d 仪式=%d 证明=%d 复核批次=%d\n",
		rule.ID, len(parties), 5, stats.Proofs, stats.Rechecks)
	return nil
}
