package main

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"google.golang.org/adk/v2/model"
	"google.golang.org/adk/v2/tool"
	"google.golang.org/genai"
)

// offlineConfig returns an offline-mode ADKConfig with a deterministic model.
func offlineConfig(responder func(*model.LLMRequest) string) ADKConfig {
	return ADKConfig{
		AppName:      "performance_evaluation_test",
		AgentName:    "performance_evaluation_agent_test",
		Description:  "Test agent for the offline ADK smoke run.",
		Instruction:  "Draft evidence-linked performance feedback.",
		Mode:         ModeOffline,
		OfflineModel: NewStaticOfflineModel("offline-test", responder),
	}
}

// stubTool is a minimal tool.Tool used only to prove the tools guard fires.
type stubTool struct{}

func (stubTool) Name() string        { return "performance-write" }
func (stubTool) Description() string { return "forbidden stub" }
func (stubTool) IsLongRunning() bool { return false }

func TestRunADKSessionOfflineSmoke(t *testing.T) {
	t.Setenv("GOOGLE_API_KEY", "")

	res, err := RunADKSession(
		context.Background(),
		offlineConfig(func(_ *model.LLMRequest) string {
			return "offline draft text"
		}),
		"manager-01",
		"sess-01",
		"Draft the performance review.",
	)
	if err != nil {
		t.Fatalf("RunADKSession() error = %v", err)
	}
	if res.Text != "offline draft text" {
		t.Fatalf("Text = %q, want %q", res.Text, "offline draft text")
	}
}

func TestRunADKSessionModes(t *testing.T) {
	tests := []struct {
		name    string
		mode    string
		wantErr string
	}{
		{
			name: "empty mode runs offline",
			mode: "",
		},
		{
			name: "offline mode runs without GOOGLE_API_KEY",
			mode: ModeOffline,
		},
		{
			name:    "live mode without key errors",
			mode:    ModeLive,
			wantErr: "GOOGLE_API_KEY",
		},
		{
			name:    "unknown mode errors",
			mode:    "quantum",
			wantErr: "unsupported mode: quantum",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("GOOGLE_API_KEY", "")
			cfg := offlineConfig(nil)
			cfg.Mode = tt.mode

			_, err := RunADKSession(
				context.Background(), cfg,
				"manager-01", "sess-modes", "prompt",
			)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("RunADKSession() err = %v, want substring %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("RunADKSession() unexpected error: %v", err)
			}
		})
	}
}

func TestRunADKSessionOfflineRequiresModel(t *testing.T) {
	t.Setenv("GOOGLE_API_KEY", "")

	_, err := RunADKSession(
		context.Background(),
		ADKConfig{Mode: ModeOffline},
		"manager-01", "sess-no-model", "prompt",
	)
	if err == nil {
		t.Fatal("RunADKSession() err = nil, want offline model requirement error")
	}
	if !strings.Contains(err.Error(), "OfflineModel") {
		t.Fatalf("err = %v, want substring %q", err, "OfflineModel")
	}
}

func TestRunADKSessionToolsNotAllowed(t *testing.T) {
	t.Setenv("GOOGLE_API_KEY", "")

	cfg := offlineConfig(nil)
	cfg.Tools = []tool.Tool{stubTool{}}

	_, err := RunADKSession(
		context.Background(), cfg,
		"manager-01", "sess-tools", "prompt",
	)
	if err == nil {
		t.Fatal("RunADKSession() err = nil, want ErrToolsNotAllowed")
	}
	if !errors.Is(err, ErrToolsNotAllowed) {
		t.Fatalf("err = %v, want errors.Is(err, ErrToolsNotAllowed)", err)
	}
}

func TestRunADKSessionOutputSchemaWiring(t *testing.T) {
	t.Setenv("GOOGLE_API_KEY", "")

	cfg := offlineConfig(func(_ *model.LLMRequest) string {
		return `{"strengths":[],"examples":[],"goals":[],"questions":[],"unknowns":[],"rubric_version":"1.0"}`
	})
	cfg.OutputSchema = FeedbackDraftOutputSchema()
	cfg.OutputKey = "feedback_draft"

	res, err := RunADKSession(
		context.Background(), cfg,
		"manager-01", "sess-schema", "Draft the review.",
	)
	if err != nil {
		t.Fatalf("RunADKSession() error = %v", err)
	}
	if res.Text == "" {
		t.Fatal("Text is empty, want the responder draft JSON")
	}
}

func TestResolveModelName(t *testing.T) {
	tests := []struct {
		name     string
		cfgModel string
		envModel string
		want     string
	}{
		{
			name: "defaults to gemini-flash-latest when unset",
			want: DefaultModelName,
		},
		{
			name:     "uses ADK_MODEL env var when config model empty",
			envModel: "gemini-2.5-flash",
			want:     "gemini-2.5-flash",
		},
		{
			name:     "explicit config model overrides ADK_MODEL",
			cfgModel: "gemini-2.5-pro",
			envModel: "gemini-2.5-flash",
			want:     "gemini-2.5-pro",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("ADK_MODEL", tt.envModel)
			got := resolveModelName(tt.cfgModel)
			if got != tt.want {
				t.Fatalf("resolveModelName(%q) = %q, want %q", tt.cfgModel, got, tt.want)
			}
		})
	}
}

func TestFeedbackDraftOutputSchema(t *testing.T) {
	s := FeedbackDraftOutputSchema()
	if s == nil {
		t.Fatal("FeedbackDraftOutputSchema() = nil")
	}
	if s.Type != genai.TypeObject {
		t.Fatalf("Type = %q, want %q", s.Type, genai.TypeObject)
	}

	for _, field := range []string{"strengths", "examples", "goals", "questions", "unknowns", "rubric_version"} {
		if _, ok := s.Properties[field]; !ok {
			t.Fatalf("schema missing property %q", field)
		}
	}
	for _, field := range []string{"strengths", "examples", "goals", "questions", "unknowns"} {
		if !slices.Contains(s.Required, field) {
			t.Fatalf("required list %v missing %q", s.Required, field)
		}
	}

	claimProps := s.Properties["strengths"].Items.Properties
	for _, field := range []string{"statement", "evidence_ids"} {
		if _, ok := claimProps[field]; !ok {
			t.Fatalf("strengths claim schema missing property %q", field)
		}
	}
}

func TestStaticOfflineModelNameAndCapabilities(t *testing.T) {
	m := NewStaticOfflineModel("offline-unit", nil)
	if m.Name() != "offline-unit" {
		t.Fatalf("Name() = %q, want %q", m.Name(), "offline-unit")
	}
	caps := m.Capabilities()
	if !caps.AcceptsOutputSchemaAndTools {
		t.Fatal("Capabilities().AcceptsOutputSchemaAndTools = false, want true")
	}
}

func TestStaticOfflineModelResponderText(t *testing.T) {
	m := NewStaticOfflineModel("offline-unit", func(req *model.LLMRequest) string {
		return "responder text"
	})

	var got *model.LLMResponse
	for resp, err := range m.GenerateContent(context.Background(), &model.LLMRequest{}, false) {
		if err != nil {
			t.Fatalf("GenerateContent() err = %v", err)
		}
		if got != nil {
			t.Fatal("GenerateContent() yielded more than one response")
		}
		got = resp
	}
	if got == nil {
		t.Fatal("GenerateContent() yielded no response")
	}
	if !got.TurnComplete {
		t.Fatal("TurnComplete = false, want true")
	}
	if got.Content == nil || len(got.Content.Parts) == 0 || got.Content.Parts[0].Text != "responder text" {
		t.Fatalf("Content = %+v, want one text part %q", got.Content, "responder text")
	}
}

func TestStaticOfflineModelDefaultDraft(t *testing.T) {
	m := NewStaticOfflineModel("offline-unit", nil)

	var got *model.LLMResponse
	for resp, err := range m.GenerateContent(context.Background(), &model.LLMRequest{}, false) {
		if err != nil {
			t.Fatalf("GenerateContent() err = %v", err)
		}
		if got != nil {
			t.Fatal("GenerateContent() yielded more than one response")
		}
		got = resp
	}
	if got == nil {
		t.Fatal("GenerateContent() yielded no response")
	}
	if !got.TurnComplete {
		t.Fatal("TurnComplete = false, want true")
	}
	text := got.Content.Parts[0].Text
	draft, err := ParseFeedbackDraft([]byte(text))
	if err != nil {
		t.Fatalf("default draft does not parse: %v\nraw: %s", err, text)
	}
	for _, f := range []struct {
		name string
		n    int
	}{
		{"strengths", len(draft.Strengths)},
		{"examples", len(draft.Examples)},
		{"goals", len(draft.Goals)},
		{"questions", len(draft.Questions)},
		{"unknowns", len(draft.Unknowns)},
	} {
		if f.n != 0 {
			t.Fatalf("default draft field %q has %d entries, want 0", f.name, f.n)
		}
	}
}

// TestModelRequestHasNoTools proves the S4 no-tools invariant at the model
// boundary: when ADKConfig.Tools is nil, the raw *model.LLMRequest the agent
// sends to the model carries no tools at all.
func TestModelRequestHasNoTools(t *testing.T) {
	t.Setenv("GOOGLE_API_KEY", "")

	var gotReq *model.LLMRequest
	res, err := RunADKSession(
		context.Background(),
		offlineConfig(func(req *model.LLMRequest) string {
			gotReq = req
			return "offline draft text"
		}),
		"manager-01",
		"sess-no-tools",
		"Draft the performance review.",
	)
	if err != nil {
		t.Fatalf("RunADKSession() error = %v", err)
	}
	if res.Text != "offline draft text" {
		t.Fatalf("Text = %q, want %q", res.Text, "offline draft text")
	}
	if gotReq == nil {
		t.Fatal("responder was never called; no *model.LLMRequest captured")
	}

	if len(gotReq.Tools) != 0 {
		t.Errorf("len(LLMRequest.Tools) = %d, want 0", len(gotReq.Tools))
	}
	if gotReq.Config != nil && len(gotReq.Config.Tools) != 0 {
		t.Errorf("len(LLMRequest.Config.Tools) = %d, want 0", len(gotReq.Config.Tools))
	}
}
