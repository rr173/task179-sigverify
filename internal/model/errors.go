// Package model 定义阈值签名仪式转录验证服务的核心实体、
// 状态机与领域错误。所有状态常量集中在各实体文件，
// 状态流转约束由 replay/proof 等业务包执行。
package model

import (
	"errors"
)

// 领域错误集合。httpapi 层据此映射 HTTP 状态码。
var (
	// ErrNotFound 目标实体不存在。
	ErrNotFound = errors.New("entity not found")
	// ErrConflict 状态或唯一性冲突（重复创建、状态机非法流转）。
	ErrConflict = errors.New("state conflict")
	// ErrInvalidInput 请求字段不合法（空名、非法阈值、未知枚举）。
	ErrInvalidInput = errors.New("invalid input")
	// ErrInvalidState 目标状态不可达（如未激活规则创建仪式）。
	ErrInvalidState = errors.New("invalid state transition")
	// ErrImmutable 实体已封存/已替代，禁止修改。
	ErrImmutable = errors.New("immutable entity")
	// ErrSignatureMismatch 事件签名与参与方公钥不匹配。
	ErrSignatureMismatch = errors.New("signature mismatch")
	// ErrChainBroken 引用哈希断裂（prev_hash 与链上不符）。
	ErrChainBroken = errors.New("event chain broken")
	// ErrRoundRegression 事件轮次倒退或超出规则轮次数。
	ErrRoundRegression = errors.New("round regression")
	// ErrDoubleCommit 同一参与方同轮次提交不同承诺。
	ErrDoubleCommit = errors.New("double commit detected")
	// ErrThresholdNotMet 有效确认数未达门限。
	ErrThresholdNotMet = errors.New("threshold not met")
	// ErrNotSealable 仪式实例当前不可封存。
	ErrNotSealable = errors.New("ceremony not sealable")
	// ErrDuplicateEvent 相同负载哈希事件重复导入。
	ErrDuplicateEvent = errors.New("duplicate event")
)
