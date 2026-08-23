// Package httpapi 提供 HTTP 接口层，路由统一以 /api 前缀暴露。
package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"

	"task179-sigverify/internal/model"
	"task179-sigverify/internal/service"
)

// Server 是 HTTP 服务。
type Server struct {
	app *service.App
	mux *http.ServeMux
}

// New 构造 HTTP 服务并注册全部路由。
func New(app *service.App) *Server {
	s := &Server{app: app, mux: http.NewServeMux()}
	s.routes()
	return s
}

// Handler 返回路由处理器。
func (s *Server) Handler() http.Handler { return s.mux }

// routes 注册全部 API。
func (s *Server) routes() {
	// 规则
	s.mux.HandleFunc("POST /api/rules", s.handleCreateRule)
	s.mux.HandleFunc("GET /api/rules", s.handleListRules)
	s.mux.HandleFunc("GET /api/rules/{id}", s.handleGetRule)
	s.mux.HandleFunc("POST /api/rules/{id}/activate", s.handleActivateRule)
	s.mux.HandleFunc("POST /api/rules/{id}/supersede", s.handleSupersedeRule)

	// 参与方
	s.mux.HandleFunc("POST /api/rules/{id}/parties", s.handleRegisterParty)
	s.mux.HandleFunc("GET /api/parties", s.handleListParties)
	s.mux.HandleFunc("GET /api/parties/{id}", s.handleGetParty)
	s.mux.HandleFunc("POST /api/parties/{id}/confirm", s.handleConfirmParty)
	s.mux.HandleFunc("POST /api/parties/{id}/exit", s.handleExitParty)
	s.mux.HandleFunc("POST /api/parties/{id}/revoke", s.handleRevokeParty)

	// 仪式
	s.mux.HandleFunc("POST /api/ceremonies", s.handleCreateCeremony)
	s.mux.HandleFunc("GET /api/ceremonies", s.handleListCeremonies)
	s.mux.HandleFunc("GET /api/ceremonies/{id}", s.handleGetCeremony)
	s.mux.HandleFunc("POST /api/ceremonies/{id}/events", s.handleImportEvents)
	s.mux.HandleFunc("GET /api/ceremonies/{id}/events", s.handleListEvents)
	s.mux.HandleFunc("POST /api/ceremonies/{id}/replay", s.handleReplay)
	s.mux.HandleFunc("GET /api/ceremonies/{id}/missing", s.handleMissing)
	s.mux.HandleFunc("GET /api/ceremonies/{id}/conflicts", s.handleConflicts)
	s.mux.HandleFunc("POST /api/ceremonies/{id}/seal", s.handleSeal)
	s.mux.HandleFunc("GET /api/ceremonies/{id}/proof", s.handleGetProof)
	s.mux.HandleFunc("POST /api/ceremonies/{id}/recheck", s.handleLateRecheck)
	s.mux.HandleFunc("GET /api/ceremonies/{id}/rechecks", s.handleListRechecks)

	// 证明 / 复核 / 统计
	s.mux.HandleFunc("GET /api/proofs", s.handleListProofs)
	s.mux.HandleFunc("GET /api/rechecks", s.handleListAllRechecks)
	s.mux.HandleFunc("GET /api/stats", s.handleStats)
}

// errorStatus 将领域错误映射为 HTTP 状态码。
func errorStatus(err error) int {
	switch {
	case errors.Is(err, model.ErrNotFound):
		return http.StatusNotFound
	case errors.Is(err, model.ErrConflict), errors.Is(err, model.ErrDuplicateEvent):
		return http.StatusConflict
	case errors.Is(err, model.ErrInvalidInput):
		return http.StatusBadRequest
	case errors.Is(err, model.ErrSignatureMismatch), errors.Is(err, model.ErrChainBroken),
		errors.Is(err, model.ErrRoundRegression), errors.Is(err, model.ErrDoubleCommit),
		errors.Is(err, model.ErrThresholdNotMet):
		return http.StatusUnprocessableEntity
	case errors.Is(err, model.ErrInvalidState), errors.Is(err, model.ErrImmutable),
		errors.Is(err, model.ErrNotSealable):
		return http.StatusUnprocessableEntity
	default:
		return http.StatusInternalServerError
	}
}

// writeJSON 输出 JSON 响应。
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("write json: %v", err)
	}
}

// writeErr 输出错误响应。
func writeErr(w http.ResponseWriter, err error) {
	status := errorStatus(err)
	msg := err.Error()
	if status == http.StatusInternalServerError {
		msg = "internal error"
		log.Printf("internal error: %v", err)
	}
	writeJSON(w, status, map[string]string{"error": msg})
}

// parseBody 解析请求体 JSON 到目标结构。
func parseBody(r *http.Request, v any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("请求体解析失败: %w", model.ErrInvalidInput)
	}
	return nil
}

// pathParam 获取路径参数。
func pathParam(r *http.Request, name string) string {
	return r.PathValue(name)
}
