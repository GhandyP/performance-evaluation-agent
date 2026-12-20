package main

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"os"
	"strings"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/llmagent"
	"google.golang.org/adk/v2/model"
	"google.golang.org/adk/v2/model/gemini"
	"google.golang.org/adk/v2/runner"
	"google.golang.org/adk/v2/session"
	"google.golang.org/adk/v2/tool"
	"google.golang.org/genai"
)

const (
	// ModeOffline selects the deterministic offline ADK model provider.
	ModeOffline = "offline"
	// ModeLive selects the Gemini API ADK model provider.
	ModeLive = "live"
	// DefaultModelName is the default Gemini model used in live mode.
	DefaultModelName = "gemini-flash-latest"
	// defaultAgentName is used when ADKConfig.AgentName is empty.
	defaultAgentName = "performance-evaluation-agent"
	// defaultOfflineDraftJSON is the minimal FeedbackDraft emitted when the
	// StaticOfflineModel has no responder.
	defaultOfflineDraftJSON = `{"strengths":[],"examples":[],"goals":[],"questions":[],"unknowns":[]}`
)

// ErrToolsNotAllowed guards the no-performance-write invariant: the agent
// must never carry a performance-write tool.
var ErrToolsNotAllowed = errors.New("performance-write tools are not allowed")

// ADKConfig configures a single ADK Go v2 agent execution.
type ADKConfig struct {
	AppName      string
	AgentName    string
	Description  string
	Instruction  string
	Mode         string
	ModelName    string
	APIKey       string
	OutputKey    string
	OutputSchema *genai.Schema
	Tools        []tool.Tool
	OfflineModel model.LLM
}

// ADKSessionResult captures the text observed from one ADK session run.
type ADKSessionResult struct {
	Text string
}

// resolveModelName returns cfgModel if set, else ADK_MODEL env var, else
// DefaultModelName.
func resolveModelName(cfgModel string) string {
	if trimmed := strings.TrimSpace(cfgModel); trimmed != "" {
		return trimmed
	}
	if envModel := strings.TrimSpace(os.Getenv("ADK_MODEL")); envModel != "" {
		return envModel
	}
	return DefaultModelName
}

// resolveLLM builds either the live Gemini model.LLM or validates the
// deterministic offline model.LLM for the configured mode.
func resolveLLM(ctx context.Context, cfg ADKConfig) (model.LLM, error) {
	mode := strings.ToLower(strings.TrimSpace(cfg.Mode))
	if mode == "" {
		mode = ModeOffline
	}

	switch mode {
	case ModeOffline:
		if cfg.OfflineModel == nil {
			return nil, errors.New("offline mode requires a non-nil OfflineModel in ADKConfig")
		}
		return cfg.OfflineModel, nil
	case ModeLive:
		apiKey := strings.TrimSpace(cfg.APIKey)
		if apiKey == "" {
			apiKey = strings.TrimSpace(os.Getenv("GOOGLE_API_KEY"))
		}
		if apiKey == "" {
			return nil, errors.New("live mode requires GOOGLE_API_KEY to be set (env or ADKConfig.APIKey)")
		}
		return gemini.NewModel(ctx, resolveModelName(cfg.ModelName), &genai.ClientConfig{
			APIKey:  apiKey,
			Backend: genai.BackendGeminiAPI,
		})
	default:
		return nil, fmt.Errorf("unsupported mode: %s", mode)
	}
}

// RunADKSession executes one ADK Go v2 session and collects the model text.
func RunADKSession(
	ctx context.Context,
	cfg ADKConfig,
	userID string,
	sessionID string,
	prompt string,
) (ADKSessionResult, error) {
	llm, err := resolveLLM(ctx, cfg)
	if err != nil {
		return ADKSessionResult{}, err
	}

	if len(cfg.Tools) > 0 {
		return ADKSessionResult{}, ErrToolsNotAllowed
	}

	agentName := strings.TrimSpace(cfg.AgentName)
	if agentName == "" {
		agentName = defaultAgentName
	}

	ag, err := llmagent.New(llmagent.Config{
		Name:         agentName,
		Description:  cfg.Description,
		Model:        llm,
		Instruction:  cfg.Instruction,
		OutputSchema: cfg.OutputSchema,
		OutputKey:    cfg.OutputKey,
		Tools:        nil,
	})
	if err != nil {
		return ADKSessionResult{}, fmt.Errorf("create ADK llmagent: %w", err)
	}

	sessSvc := session.InMemoryService()
	created, err := sessSvc.Create(ctx, &session.CreateRequest{
		AppName:   cfg.AppName,
		UserID:    userID,
		SessionID: sessionID,
	})
	if err != nil {
		return ADKSessionResult{}, fmt.Errorf("create ADK session: %w", err)
	}

	r, err := runner.New(runner.Config{
		AppName:        cfg.AppName,
		Agent:          ag,
		SessionService: sessSvc,
	})
	if err != nil {
		return ADKSessionResult{}, fmt.Errorf("create ADK runner: %w", err)
	}

	var sb strings.Builder
	for ev, err := range r.Run(ctx, userID, created.Session.ID(), genai.NewContentFromText(prompt, genai.RoleUser), agent.RunConfig{}) {
		if err != nil {
			return ADKSessionResult{}, fmt.Errorf("run ADK session: %w", err)
		}
		if ev == nil || ev.Content == nil {
			continue
		}
		for _, p := range ev.Content.Parts {
			sb.WriteString(p.Text)
		}
	}

	return ADKSessionResult{Text: sb.String()}, nil
}

// FeedbackDraftOutputSchema returns the genai.Schema describing the
// evidence-linked FeedbackDraft JSON object the agent must emit.
func FeedbackDraftOutputSchema() *genai.Schema {
	claimSchema := &genai.Schema{
		Type: genai.TypeObject,
		Properties: map[string]*genai.Schema{
			"statement": {Type: genai.TypeString, Description: "One claim about the person's performance."},
			"evidence_ids": {
				Type:        genai.TypeArray,
				Description: "IDs of evidence notes grounding this claim.",
				Items:       &genai.Schema{Type: genai.TypeString},
			},
		},
		Required: []string{"statement", "evidence_ids"},
	}

	developmentGoalSchema := &genai.Schema{
		Type: genai.TypeObject,
		Properties: map[string]*genai.Schema{
			"title": {Type: genai.TypeString, Description: "Forward-looking development goal."},
			"evidence_ids": {
				Type:        genai.TypeArray,
				Description: "Optional IDs of evidence notes supporting this goal.",
				Items:       &genai.Schema{Type: genai.TypeString},
			},
		},
		Required: []string{"title"},
	}

	questionSchema := &genai.Schema{
		Type: genai.TypeObject,
		Properties: map[string]*genai.Schema{
			"question": {Type: genai.TypeString, Description: "Open question routed back to the manager."},
			"reason":   {Type: genai.TypeString, Description: "Why this could not be drafted from the evidence."},
		},
		Required: []string{"question"},
	}

	unknownSchema := &genai.Schema{
		Type: genai.TypeObject,
		Properties: map[string]*genai.Schema{
			"description": {Type: genai.TypeString, Description: "Something the evidence cannot answer."},
		},
		Required: []string{"description"},
	}

	return &genai.Schema{
		Type: genai.TypeObject,
		Properties: map[string]*genai.Schema{
			"strengths": {
				Type:        genai.TypeArray,
				Description: "Claims grounded in evidence notes.",
				Items:       claimSchema,
			},
			"examples": {
				Type:        genai.TypeArray,
				Description: "Concrete examples grounded in evidence notes.",
				Items:       claimSchema,
			},
			"goals": {
				Type:        genai.TypeArray,
				Description: "Forward-looking development goals.",
				Items:       developmentGoalSchema,
			},
			"questions": {
				Type:        genai.TypeArray,
				Description: "Open questions instead of ungrounded claims.",
				Items:       questionSchema,
			},
			"unknowns": {
				Type:        genai.TypeArray,
				Description: "Gaps the evidence cannot answer.",
				Items:       unknownSchema,
			},
			"rubric_version": {
				Type:        genai.TypeString,
				Description: "Version of the rubric used to draft the feedback.",
			},
		},
		Required: []string{"strengths", "examples", "goals", "questions", "unknowns"},
	}
}

// StaticOfflineModel is a minimal deterministic model.LLM used for zero-key
// offline runs and smoke tests; it never performs external API calls.
type StaticOfflineModel struct {
	modelName string
	responder func(req *model.LLMRequest) string
}

// NewStaticOfflineModel builds a deterministic offline model.LLM. A nil
// responder yields a minimal valid FeedbackDraft JSON string.
func NewStaticOfflineModel(name string, responder func(*model.LLMRequest) string) *StaticOfflineModel {
	return &StaticOfflineModel{
		modelName: name,
		responder: responder,
	}
}

// Name returns the model identifier.
func (m *StaticOfflineModel) Name() string {
	return m.modelName
}

// Capabilities reports native support for schema + tools in deterministic
// offline mode.
func (m *StaticOfflineModel) Capabilities() model.Capabilities {
	return model.Capabilities{AcceptsOutputSchemaAndTools: true}
}

// GenerateContent yields a single deterministic LLMResponse without external
// API calls.
func (m *StaticOfflineModel) GenerateContent(_ context.Context, req *model.LLMRequest, _ bool) iter.Seq2[*model.LLMResponse, error] {
	return func(yield func(*model.LLMResponse, error) bool) {
		text := defaultOfflineDraftJSON
		if m.responder != nil {
			text = m.responder(req)
		}
		yield(&model.LLMResponse{
			Content:      genai.NewContentFromText(text, genai.RoleModel),
			TurnComplete: true,
		}, nil)
	}
}
