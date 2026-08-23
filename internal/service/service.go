// Package service 是应用编排层：聚合 store、rule、party、
// ceremony、replay、proof 各模块，为 HTTP 层提供统一入口。
package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"

	"task179-sigverify/internal/ceremony"
	"task179-sigverify/internal/model"
	"task179-sigverify/internal/party"
	"task179-sigverify/internal/proof"
	"task179-sigverify/internal/replay"
	"task179-sigverify/internal/rule"
	"task179-sigverify/internal/store"
)

// App 聚合全部领域能力。
type App struct {
	St       *store.Store
	Rules    *rule.Service
	Parties  *party.Service
	Ceremonies *ceremony.Service
	Engine   *replay.Engine
	Sealer   *proof.Sealer

	rules    *store.RuleRepo
	partiesR *store.PartyRepo
	ceremoniesR *store.CeremonyRepo
	eventsR  *store.EventRepo
	proofsR  *store.ProofRepo
	rechecksR *store.RecheckRepo
}

// New 构造应用。
func New(st *store.Store) *App {
	rulesRepo := store.NewRuleRepo()
	partiesRepo := store.NewPartyRepo()
	cerRepo := store.NewCeremonyRepo()
	evRepo := store.NewEventRepo()
	proofRepo := store.NewProofRepo()
	recheckRepo := store.NewRecheckRepo()

	engine := replay.NewEngine(st, evRepo, cerRepo, &partyResolver{st: st, repo: partiesRepo})
	sealer := proof.NewSealer(st, cerRepo, evRepo, proofRepo, partiesRepo)

	return &App{
		St:          st,
		Rules:       rule.NewService(st, rulesRepo, partiesRepo),
		Parties:     party.NewService(st, partiesRepo, rulesRepo),
		Ceremonies:  ceremony.NewService(st, engine),
		Engine:      engine,
		Sealer:      sealer,
		rules:       rulesRepo,
		partiesR:    partiesRepo,
		ceremoniesR: cerRepo,
		eventsR:     evRepo,
		proofsR:     proofRepo,
		rechecksR:   recheckRepo,
	}
}

// partyResolver 适配 replay.PartyResolver 接口。
type partyResolver struct {
	st   *store.Store
	repo *store.PartyRepo
}

// PartyByID 返回参与方。
func (r *partyResolver) PartyByID(ctx context.Context, id string) (*model.Party, error) {
	return r.repo.Get(ctx, r.st.DB(), id)
}

// NewID 生成短随机 ID，前缀区分实体类型。
func NewID(prefix string) string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano())
	}
	return prefix + "-" + hex.EncodeToString(b)
}

// ---- 规则 ----

// CreateRule 创建规则。
func (a *App) CreateRule(ctx context.Context, name, desc string, threshold, totalParties int, rounds []model.RoundSpec) (*model.CeremonyRule, error) {
	return a.Rules.Create(ctx, name, desc, threshold, totalParties, rounds)
}

// ListRules 列出全部规则。
func (a *App) ListRules(ctx context.Context) ([]*model.CeremonyRule, error) {
	return a.rules.List(ctx, a.St.DB())
}

// GetRule 查询规则。
func (a *App) GetRule(ctx context.Context, id string) (*model.CeremonyRule, error) {
	return a.rules.Get(ctx, a.St.DB(), id)
}

// ActivateRule 激活规则。
func (a *App) ActivateRule(ctx context.Context, id string) (*model.CeremonyRule, error) {
	return a.Rules.Activate(ctx, id)
}

// SupersedeRule 替代规则。
func (a *App) SupersedeRule(ctx context.Context, id string) (*model.CeremonyRule, error) {
	return a.Rules.Supersede(ctx, id)
}

// ---- 参与方 ----

// RegisterParty 登记参与方。
func (a *App) RegisterParty(ctx context.Context, ruleID, name, pubKeyHex string) (*model.Party, error) {
	return a.Parties.Register(ctx, ruleID, name, pubKeyHex)
}

// ListParties 列出规则下参与方。
func (a *App) ListParties(ctx context.Context, ruleID string) ([]*model.Party, error) {
	if ruleID != "" {
		return a.partiesR.ListByRule(ctx, a.St.DB(), ruleID)
	}
	// 全量：遍历规则合并（简化：按需使用 ruleID 过滤）。
	all, err := a.partiesR.ListByRule(ctx, a.St.DB(), ruleID)
	if err != nil {
		return nil, err
	}
	return all, nil
}

// GetParty 查询参与方。
func (a *App) GetParty(ctx context.Context, id string) (*model.Party, error) {
	return a.partiesR.Get(ctx, a.St.DB(), id)
}

// ConfirmParty 确认参与。
func (a *App) ConfirmParty(ctx context.Context, id string) (*model.Party, error) {
	return a.Parties.Confirm(ctx, id)
}

// ExitParty 退出参与。
func (a *App) ExitParty(ctx context.Context, id string) (*model.Party, error) {
	return a.Parties.Exit(ctx, id)
}

// RevokeParty 撤销参与。
func (a *App) RevokeParty(ctx context.Context, id string) (*model.Party, error) {
	return a.Parties.Revoke(ctx, id)
}

// ---- 仪式 ----

// CreateCeremony 创建仪式实例。
func (a *App) CreateCeremony(ctx context.Context, ruleID string) (*model.Ceremony, error) {
	return a.Ceremonies.Create(ctx, ruleID)
}

// ListCeremonies 列出全部仪式。
func (a *App) ListCeremonies(ctx context.Context) ([]*model.Ceremony, error) {
	return a.ceremoniesR.List(ctx, a.St.DB())
}

// GetCeremony 查询仪式。
func (a *App) GetCeremony(ctx context.Context, id string) (*model.Ceremony, error) {
	return a.ceremoniesR.Get(ctx, a.St.DB(), id)
}

// ImportEvents 导入事件并重放。
func (a *App) ImportEvents(ctx context.Context, ceremonyID string, inputs []model.EventInput) (*replay.ReplayResult, error) {
	return a.Ceremonies.ImportEvents(ctx, ceremonyID, inputs)
}

// ListEvents 列出仪式事件。
func (a *App) ListEvents(ctx context.Context, ceremonyID string) ([]*model.TranscriptEvent, error) {
	return a.eventsR.ListByCeremony(ctx, a.St.DB(), ceremonyID)
}

// Replay 重放仪式。
func (a *App) Replay(ctx context.Context, ceremonyID string) (*replay.ReplayResult, error) {
	return a.Engine.Replay(ctx, ceremonyID)
}

// Missing 仪式缺失项。
func (a *App) Missing(ctx context.Context, ceremonyID string) (*replay.MissingReport, error) {
	return a.Engine.Missing(ctx, ceremonyID)
}

// Conflicts 仪式冲突证据。
func (a *App) Conflicts(ctx context.Context, ceremonyID string) (*replay.ConflictsReport, error) {
	return a.Engine.Conflicts(ctx, ceremonyID)
}

// Seal 封存仪式并生成证明。
func (a *App) Seal(ctx context.Context, ceremonyID string) (*model.SealedProof, error) {
	return a.Sealer.Seal(ctx, ceremonyID)
}

// GetProof 查询仪式证明。
func (a *App) GetProof(ctx context.Context, ceremonyID string) (*model.SealedProof, error) {
	return a.proofsR.GetByCeremony(ctx, a.St.DB(), ceremonyID)
}

// ListProofs 列出全部证明。
func (a *App) ListProofs(ctx context.Context) ([]*model.SealedProof, error) {
	return a.proofsR.List(ctx, a.St.DB())
}

// LateEventRecheck 迟到事件复核批次。
func (a *App) LateEventRecheck(ctx context.Context, ceremonyID, reason string, inputs []model.EventInput) (*model.RecheckBatch, error) {
	return a.Ceremonies.LateEventRecheck(ctx, ceremonyID, reason, inputs)
}

// ListRechecks 列出仪式复核批次。
func (a *App) ListRechecks(ctx context.Context, ceremonyID string) ([]*model.RecheckBatch, error) {
	return a.rechecksR.ListByCeremony(ctx, a.St.DB(), ceremonyID)
}

// ListAllRechecks 列出全部复核批次。
func (a *App) ListAllRechecks(ctx context.Context) ([]*model.RecheckBatch, error) {
	return a.rechecksR.ListAll(ctx, a.St.DB())
}

// ---- 统计 ----

// Stats 汇总统计。
type Stats struct {
	Rules       map[string]int `json:"rules"`
	Parties     map[string]int `json:"parties"`
	Ceremonies  map[string]int `json:"ceremonies"`
	Events      map[string]int `json:"events"`
	Proofs      int            `json:"proofs"`
	Rechecks    int            `json:"rechecks"`
}

// ComputeStats 计算统计信息。
func (a *App) ComputeStats(ctx context.Context) (*Stats, error) {
	rules, err := a.rules.List(ctx, a.St.DB())
	if err != nil {
		return nil, err
	}
	ceremonies, err := a.ceremoniesR.List(ctx, a.St.DB())
	if err != nil {
		return nil, err
	}
	proofs, err := a.proofsR.List(ctx, a.St.DB())
	if err != nil {
		return nil, err
	}
	rechecks, err := a.rechecksR.ListAll(ctx, a.St.DB())
	if err != nil {
		return nil, err
	}
	st := &Stats{
		Rules:      countByStatus(rules, func(r *model.CeremonyRule) string { return string(r.Status) }),
		Parties:    map[string]int{},
		Ceremonies: countByStatus(ceremonies, func(c *model.Ceremony) string { return string(c.Status) }),
		Events:     map[string]int{},
		Proofs:     len(proofs),
		Rechecks:   len(rechecks),
	}
	// 参与方与事件统计需遍历各规则/仪式（简化实现：逐规则统计）。
	for _, r := range rules {
		cnt, err := a.partiesR.CountByStatus(ctx, a.St.DB(), r.ID)
		if err != nil {
			return nil, err
		}
		for k, v := range cnt {
			st.Parties[string(k)] += v
		}
	}
	for _, c := range ceremonies {
		cnt, err := a.eventsR.CountByStatus(ctx, a.St.DB(), c.ID)
		if err != nil {
			return nil, err
		}
		for k, v := range cnt {
			st.Events[string(k)] += v
		}
	}
	return st, nil
}

func countByStatus[T any](items []T, f func(T) string) map[string]int {
	m := map[string]int{}
	for _, it := range items {
		m[f(it)]++
	}
	return m
}
