// Package replay 实现转录事件重放引擎：按导入序号遍历事件，
// 对每个事件执行签名/链/轮次/资格验证，推导事件状态；
// 汇总各轮次有效确认数判定仪式实例状态（可封存/待补充/失效）。
package replay

import (
	"context"
	"fmt"
	"sort"
	"time"

	"task179-sigverify/internal/model"
	"task179-sigverify/internal/store"
	"task179-sigverify/internal/verify"
)

// PartyResolver 提供事件参与方的资格与公钥查询。
type PartyResolver interface {
	// PartyByID 返回参与方；不存在返回 model.ErrNotFound。
	PartyByID(ctx context.Context, id string) (*model.Party, error)
}

// Engine 重放引擎。
type Engine struct {
	st       *store.Store
	eventR   *store.EventRepo
	ceremonyR *store.CeremonyRepo
	parties  PartyResolver
	now      func() time.Time
}

// NewEngine 构造重放引擎。
func NewEngine(st *store.Store, eventR *store.EventRepo, ceremonyR *store.CeremonyRepo, parties PartyResolver) *Engine {
	return &Engine{st: st, eventR: eventR, ceremonyR: ceremonyR, parties: parties, now: time.Now}
}

// ReplayResult 一次重放的汇总结果。
type ReplayResult struct {
	Status        model.CeremonyStatus `json:"status"`
	InvalidReason string               `json:"invalidReason,omitempty"`
	MissingRounds []int                `json:"missingRounds,omitempty"`
	ValidCount    int                  `json:"validCount"`
	EventCount    int                  `json:"eventCount"`
	LastEventHash string               `json:"lastEventHash"`
	ThresholdMet  bool                 `json:"thresholdMet"`
}

// Replay 对仪式实例执行全量重放：所有事件按 seq 升序重推状态，
// 最后汇总判定实例状态并落库。
func (e *Engine) Replay(ctx context.Context, ceremonyID string) (*ReplayResult, error) {
	cer, err := e.ceremonyR.Get(ctx, e.st.DB(), ceremonyID)
	if err != nil {
		return nil, err
	}
	if cer.Terminal() {
		return nil, fmt.Errorf("%w: 仪式已进入终态（%s）", model.ErrInvalidState, cer.Status)
	}
	events, err := e.eventR.ListByCeremony(ctx, e.st.DB(), ceremonyID)
	if err != nil {
		return nil, err
	}
	// 参与者公钥快照：以当前库内参与方为准。
	partyMap := map[string]*model.Party{}
	for _, pid := range cer.PartyIDs {
		p, err := e.parties.PartyByID(ctx, pid)
		if err != nil {
			return nil, fmt.Errorf("加载参与方 %s: %w", pid, err)
		}
		partyMap[pid] = p
	}

	// 按轮次记录每个参与方的有效承诺哈希（双重提交检测）。
	committed := map[int]map[string]string{} // round -> partyID -> payloadHash
	var lastValidHash string
	validEvents := 0

	// 第一遍：签名/链/轮次/资格验证，标记 valid 或 invalid/conflict。
	for _, ev := range events {
		if ev.Status == model.EventDuplicate {
			continue // 幂等跳过，不参与重放
		}
		reason := e.verifyEvent(ctx, ev, cer, partyMap, lastValidHash, committed)
		if reason != "" {
			if err := e.eventR.UpdateStatus(ctx, e.st.DB(), ev.ID, model.EventInvalid, reason); err != nil {
				return nil, err
			}
			continue
		}
		if err := e.eventR.UpdateStatus(ctx, e.st.DB(), ev.ID, model.EventValid, ""); err != nil {
			return nil, err
		}
		// 双重提交（同参与方同轮不同承诺）标记 conflict。
		if ev.Kind == model.KindCommit {
			roundMap := committed[ev.Round]
			if prev, ok := roundMap[ev.PartyID]; ok && prev != ev.PayloadHash {
				if err := e.eventR.UpdateStatus(ctx, e.st.DB(), ev.ID, model.EventConflict, "同一参与方同一轮次提交不同承诺"); err != nil {
					return nil, err
				}
				continue
			}
			if roundMap == nil {
				roundMap = map[string]string{}
				committed[ev.Round] = roundMap
			}
			roundMap[ev.PartyID] = ev.PayloadHash
		}
		lastValidHash = ev.PayloadHash
		validEvents++
	}

	// 第二遍：读取重放后的状态，统计每轮有效确认（按参与方去重）。
	events2, err := e.eventR.ListByCeremony(ctx, e.st.DB(), ceremonyID)
	if err != nil {
		return nil, err
	}
	roundStats := map[int]map[string]bool{}
	hasInvalid := false
	hasConflict := false
	var conflictReason string
	for _, ev := range events2 {
		switch ev.Status {
		case model.EventInvalid:
			hasInvalid = true
		case model.EventConflict:
			hasConflict = true
			conflictReason = ev.Reason
		case model.EventValid:
			if roundStats[ev.Round] == nil {
				roundStats[ev.Round] = map[string]bool{}
			}
			roundStats[ev.Round][ev.PartyID] = true
		}
	}

	// 门限判定：每轮最小确认数来自规则定义。
	rule, err := e.loadRule(ctx, cer.RuleID)
	if err != nil {
		return nil, err
	}
	var missing []int
	allMet := true
	for _, rd := range rule.Rounds {
		if len(roundStats[rd.Number]) < rd.MinConfirm {
			missing = append(missing, rd.Number)
			allMet = false
		}
	}

	res := &ReplayResult{
		EventCount:    len(events2),
		ValidCount:    validEvents,
		LastEventHash: lastValidHash,
		MissingRounds: missing,
		ThresholdMet:  allMet,
	}
	switch {
	case hasInvalid:
		res.Status = model.CeremonyInvalid
		res.InvalidReason = "存在无效事件，仪式证据失效"
	case hasConflict:
		res.Status = model.CeremonyInvalid
		res.InvalidReason = conflictReason
	case !allMet:
		res.Status = model.CeremonyPendingSupplement
	default:
		res.Status = model.CeremonySealable
	}

	at := e.now()
	if err := e.ceremonyR.ApplyStatus(ctx, e.st.DB(), ceremonyID, store.CeremonyStatusUpdate{
		Status:        res.Status,
		LastEventHash: lastValidHash,
		LastReplayAt:  &at,
		InvalidReason: res.InvalidReason,
		MissingRounds: res.MissingRounds,
	}); err != nil {
		return nil, err
	}
	return res, nil
}

// verifyEvent 对单个事件执行验证，返回非空 reason 表示无效。
func (e *Engine) verifyEvent(ctx context.Context, ev *model.TranscriptEvent, cer *model.Ceremony,
	partyMap map[string]*model.Party, lastValidHash string, committed map[int]map[string]string) string {
	p, ok := partyMap[ev.PartyID]
	if !ok {
		return "参与方不属于该仪式"
	}
	// 资格校验：仅已确认参与方的事件可被采纳为有效证据。
	// 已撤销/已退出/未确认的参与方提交一律无效，且会使仪式失效。
	if !p.Eligible() {
		return fmt.Sprintf("参与方状态 %s 无资格，事件无效", p.Status)
	}
	// 轮次范围与事件类型。
	rule, err := e.loadRule(ctx, cer.RuleID)
	if err != nil {
		return "规则加载失败"
	}
	if ev.Round < 1 || ev.Round > rule.MaxRound() {
		return fmt.Sprintf("轮次 %d 超出范围", ev.Round)
	}
	rd, ok := rule.Round(ev.Round)
	if !ok {
		return fmt.Sprintf("轮次 %d 未定义", ev.Round)
	}
	if !rd.KindAllowed(string(ev.Kind)) {
		return fmt.Sprintf("事件类型 %s 不允许在轮次 %d", ev.Kind, ev.Round)
	}
	// 签名验证。
	if err := verify.VerifySignature(p.PublicKey, ev.Payload, ev.Signature); err != nil {
		return "签名验证失败"
	}
	// 负载哈希自洽。
	if verify.HashPayload(ev.Payload) != ev.PayloadHash {
		return "负载哈希不一致"
	}
	// 链式引用。
	isFirst := lastValidHash == ""
	if err := verify.VerifyChain(ev.PrevHash, lastValidHash, isFirst); err != nil {
		return err.Error()
	}
	return ""
}

// loadRule 读取规则（带缓存未做，直接查库）。
func (e *Engine) loadRule(ctx context.Context, ruleID string) (*model.CeremonyRule, error) {
	repo := store.NewRuleRepo()
	return repo.Get(ctx, e.st.DB(), ruleID)
}

// SortBySeq 按序号排序（供外部使用）。
func SortBySeq(events []*model.TranscriptEvent) {
	sort.Slice(events, func(i, j int) bool { return events[i].Seq < events[j].Seq })
}
