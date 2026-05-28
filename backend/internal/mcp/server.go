package mcp

import (
	"encoding/json"
	"net/http"

	"github.com/gorilla/mux"
	"github.com/trace-fitness/trace/internal/auth"
)

// Server exposes the MCP registry over HTTP.
// All endpoints require a valid JWT (enforced via auth.Middleware).
type Server struct {
	registry  *Registry
	validator *auth.Validator
}

func NewServer(registry *Registry, validator *auth.Validator) *Server {
	return &Server{registry: registry, validator: validator}
}

func (s *Server) Mount(r *mux.Router) {
	sub := r.PathPrefix("/mcp").Subrouter()
	sub.Use(s.validator.Middleware)

	sub.HandleFunc("/tools", s.listTools).Methods(http.MethodGet)
	sub.HandleFunc("/tools/{name}/call", s.callTool).Methods(http.MethodPost)
}

// GET /mcp/tools
func (s *Server) listTools(w http.ResponseWriter, r *http.Request) {
	type toolMeta struct {
		Name        string                 `json:"name"`
		Description string                 `json:"description"`
		InputSchema map[string]interface{} `json:"input_schema"`
	}
	var out []toolMeta
	for _, t := range s.registry.List() {
		out = append(out, toolMeta{t.Name, t.Description, t.InputSchema})
	}
	writeJSON(w, http.StatusOK, out)
}

// POST /mcp/tools/{name}/call
func (s *Server) callTool(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	name := mux.Vars(r)["name"]
	tool, ok := s.registry.Get(name)
	if !ok {
		http.Error(w, "unknown tool: "+name, http.StatusNotFound)
		return
	}

	var params map[string]interface{}
	if err := json.NewDecoder(r.Body).Decode(&params); err != nil {
		params = map[string]interface{}{}
	}

	result, err := tool.Handler(r.Context(), userID, params)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"result": result})
}

func writeJSON(w http.ResponseWriter, code int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
