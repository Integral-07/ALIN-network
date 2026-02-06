package llm

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"
)

// Service represents the LLM service
type Service struct {
	ollamaURL string
	model     string
}

// NewService creates a new LLM service
func NewService(ollamaURL, model string) *Service {
	return &Service{
		ollamaURL: ollamaURL,
		model:     model,
	}
}

// InferRequest represents an inference request
type InferRequest struct {
	Prompt string `json:"prompt"`
	Model  string `json:"model,omitempty"`
}

// InferResponse represents an inference response
type InferResponse struct {
	Response   string `json:"response"`
	Model      string `json:"model"`
	DurationMs int64  `json:"duration_ms"`
	Error      string `json:"error,omitempty"`
}

// HandleInfer handles POST /infer
func (s *Service) HandleInfer(w http.ResponseWriter, r *http.Request) {
	// CORS headers
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
	w.Header().Set("Content-Type", "application/json")

	if r.Method == "OPTIONS" {
		w.WriteHeader(http.StatusOK)
		return
	}

	if r.Method != "POST" {
		w.WriteHeader(http.StatusMethodNotAllowed)
		json.NewEncoder(w).Encode(InferResponse{Error: "Method not allowed"})
		return
	}

	var req InferRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(InferResponse{Error: "Invalid request body"})
		return
	}

	if req.Prompt == "" {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(InferResponse{Error: "Prompt is required"})
		return
	}

	model := req.Model
	if model == "" {
		model = s.model
	}

	log.Printf("[LLM] Inference request: model=%s, prompt_len=%d", model, len(req.Prompt))

	start := time.Now()
	response, err := s.callOllama(req.Prompt, model)
	duration := time.Since(start)

	if err != nil {
		log.Printf("[LLM] Ollama error: %v", err)
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(InferResponse{Error: err.Error()})
		return
	}

	log.Printf("[LLM] Inference complete: %d bytes in %v", len(response), duration)

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(InferResponse{
		Response:   response,
		Model:      model,
		DurationMs: duration.Milliseconds(),
	})
}

// HandleHealth handles GET /health
func (s *Service) HandleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	// Check Ollama connectivity
	resp, err := http.Get(s.ollamaURL + "/api/tags")
	status := "ok"
	if err != nil {
		status = "ollama_unavailable"
	} else {
		resp.Body.Close()
	}

	json.NewEncoder(w).Encode(map[string]interface{}{
		"status":     status,
		"ollama_url": s.ollamaURL,
		"model":      s.model,
		"timestamp":  time.Now().Format(time.RFC3339),
	})
}

func (s *Service) callOllama(prompt, model string) (string, error) {
	reqBody, _ := json.Marshal(map[string]interface{}{
		"model":  model,
		"prompt": prompt,
		"stream": false,
	})

	resp, err := http.Post(s.ollamaURL+"/api/generate", "application/json", bytes.NewReader(reqBody))
	if err != nil {
		return "", fmt.Errorf("ollama request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("ollama returned status %d: %s", resp.StatusCode, string(body))
	}

	var result struct {
		Response string `json:"response"`
		Error    string `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", fmt.Errorf("failed to decode ollama response: %w", err)
	}

	if result.Error != "" {
		return "", fmt.Errorf("ollama error: %s", result.Error)
	}

	return result.Response, nil
}
