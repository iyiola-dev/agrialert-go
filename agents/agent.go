package agents

import (
	"context"
	"fmt"
	"log"
	"strings"

	"google.golang.org/genai"

	"google.golang.org/adk/agent"
	"google.golang.org/adk/agent/llmagent"
	"google.golang.org/adk/agent/workflowagents/parallelagent"
	"google.golang.org/adk/agent/workflowagents/sequentialagent"
	"google.golang.org/adk/model"
	"google.golang.org/adk/model/gemini"
)

const DefaultModel = "gemini-2.5-flash"

// NewRootAgent creates the full agent tree:
//
//	sequentialagent (root)
//	  ├── parallelagent (fan-out: runs 4 specialists concurrently)
//	  │     ├── diagnosis_agent   (OutputKey: "diagnosis_output")
//	  │     ├── treatment_agent   (OutputKey: "treatment_output")
//	  │     ├── market_agent      (OutputKey: "market_output")
//	  │     └── weather_agent     (OutputKey: "weather_output")
//	  └── synthesizer_agent (fan-in: reads state, produces final report)
func NewRootAgent(ctx context.Context, apiKey string) (agent.Agent, error) {
	newModel := func() (model.LLM, error) {
		return gemini.NewModel(ctx, DefaultModel, &genai.ClientConfig{
			APIKey:  apiKey,
			Backend: genai.BackendGeminiAPI,
		})
	}

	// --- Specialist agents (each saves output to session state via OutputKey) ---

	diagModel, err := newModel()
	if err != nil {
		return nil, fmt.Errorf("diagnosis model: %w", err)
	}
	diagnosisAgent, err := llmagent.New(llmagent.Config{
		Name:        "diagnosis_agent",
		Description: "Identifies crop diseases and pests from symptom descriptions.",
		Model:       diagModel,
		Instruction: "You are an expert agricultural pathologist. " +
			"Given a farmer's crop symptom description, identify the most likely " +
			"disease or pest. Include: disease name, confidence (high/medium/low), " +
			"affected crop, and which symptoms match. Be concise.",
		OutputKey: "diagnosis_output",
		GenerateContentConfig: &genai.GenerateContentConfig{
			Temperature:     genai.Ptr(float32(0.7)),
			MaxOutputTokens: 1024,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("diagnosis agent: %w", err)
	}

	treatModel, err := newModel()
	if err != nil {
		return nil, fmt.Errorf("treatment model: %w", err)
	}
	treatmentAgent, err := llmagent.New(llmagent.Config{
		Name:        "treatment_agent",
		Description: "Recommends practical treatments for crop problems.",
		Model:       treatModel,
		Instruction: "You are an experienced agricultural extension officer. " +
			"Given a farmer's crop problem description, recommend practical treatments. " +
			"Include: chemical treatments (with specific product names), organic alternatives, " +
			"application methods, and safety precautions. Focus on solutions available in Nigeria. " +
			"Be concise and actionable.",
		OutputKey: "treatment_output",
		GenerateContentConfig: &genai.GenerateContentConfig{
			Temperature:     genai.Ptr(float32(0.7)),
			MaxOutputTokens: 1024,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("treatment agent: %w", err)
	}

	marketModel, err := newModel()
	if err != nil {
		return nil, fmt.Errorf("market model: %w", err)
	}
	marketAgent, err := llmagent.New(llmagent.Config{
		Name:        "market_agent",
		Description: "Estimates agricultural input costs in Nigerian Naira.",
		Model:       marketModel,
		Instruction: "You are an agricultural market analyst specializing in Nigerian input prices. " +
			"Given a farmer's crop problem, estimate the cost of recommended treatments and inputs. " +
			"Provide prices in Nigerian Naira (NGN). Include: product names, quantities needed per hectare, " +
			"estimated unit prices, total cost, and where to buy (e.g., local agro-dealers). Be concise.",
		OutputKey: "market_output",
		GenerateContentConfig: &genai.GenerateContentConfig{
			Temperature:     genai.Ptr(float32(0.7)),
			MaxOutputTokens: 1024,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("market agent: %w", err)
	}

	weatherModel, err := newModel()
	if err != nil {
		return nil, fmt.Errorf("weather model: %w", err)
	}
	weatherAgent, err := llmagent.New(llmagent.Config{
		Name:        "weather_agent",
		Description: "Advises on treatment timing based on weather and season.",
		Model:       weatherModel,
		Instruction: "You are a meteorological advisor for Nigerian farmers. " +
			"Given a farmer's crop problem and location, advise on the best timing for treatment application. " +
			"Consider: current season, rainfall patterns, temperature, humidity, and how weather affects " +
			"treatment effectiveness. Include best time of day to apply, weather conditions to avoid, " +
			"and seasonal considerations. Be concise.",
		OutputKey: "weather_output",
		GenerateContentConfig: &genai.GenerateContentConfig{
			Temperature:     genai.Ptr(float32(0.7)),
			MaxOutputTokens: 1024,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("weather agent: %w", err)
	}

	// --- Parallel agent: runs all 4 specialists concurrently ---

	parallel, err := parallelagent.New(parallelagent.Config{
		AgentConfig: agent.Config{
			Name:        "specialist_agents",
			Description: "Runs all specialist agents in parallel.",
			SubAgents:   []agent.Agent{diagnosisAgent, treatmentAgent, marketAgent, weatherAgent},
		},
	})
	if err != nil {
		return nil, fmt.Errorf("parallel agent: %w", err)
	}

	// --- Synthesizer agent: reads outputs from state and produces final report ---

	synthModel, err := newModel()
	if err != nil {
		return nil, fmt.Errorf("synthesizer model: %w", err)
	}
	synthesizer, err := llmagent.New(llmagent.Config{
		Name:        "synthesizer_agent",
		Description: "Synthesizes specialist outputs into a farmer-friendly report.",
		Model:       synthModel,
		InstructionProvider: func(ctx agent.ReadonlyContext) (string, error) {
			stateKeys := []struct {
				key   string
				label string
			}{
				{"diagnosis_output", "Diagnosis Agent"},
				{"treatment_output", "Treatment Agent"},
				{"market_output", "Market Agent"},
				{"weather_output", "Weather Agent"},
			}

			var sb strings.Builder
			sb.WriteString("You are AgriAlert, an agricultural intelligence system for Nigerian farmers. " +
				"You have received analysis from four specialist agents. Here are their outputs:\n\n")

			for _, sk := range stateKeys {
				val, err := ctx.ReadonlyState().Get(sk.key)
				text := ""
				if err == nil {
					text, _ = val.(string)
				}
				if text == "" {
					text = "(No analysis available)"
				}
				log.Printf("[SYNTH] %s: %d chars", sk.label, len(text))
				sb.WriteString(fmt.Sprintf("--- %s ---\n%s\n\n", sk.label, text))
			}

			sb.WriteString("Synthesize these into a single farmer-friendly report with these sections:\n" +
				"**What's Wrong** — the diagnosis\n" +
				"**How to Fix It** — treatment steps\n" +
				"**What to Buy & Cost** — inputs with NGN prices\n" +
				"**When to Apply** — timing advice\n" +
				"**Quick Summary** — 2-3 bullet points\n\n" +
				"Keep the final report under 400 words. Use plain, simple language.")

			return sb.String(), nil
		},
		IncludeContents: llmagent.IncludeContentsNone,
		GenerateContentConfig: &genai.GenerateContentConfig{
			Temperature:     genai.Ptr(float32(0.7)),
			MaxOutputTokens: 2048,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("synthesizer agent: %w", err)
	}

	// --- Root: sequential agent [parallel → synthesizer] ---

	root, err := sequentialagent.New(sequentialagent.Config{
		AgentConfig: agent.Config{
			Name:        "agrialert_orchestrator",
			Description: "AgriAlert multi-agent crop intelligence system.",
			SubAgents:   []agent.Agent{parallel, synthesizer},
		},
	})
	if err != nil {
		return nil, fmt.Errorf("root agent: %w", err)
	}

	return root, nil
}
