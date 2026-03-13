package main

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/joho/godotenv"
	"google.golang.org/genai"

	"google.golang.org/adk/agent"
	"google.golang.org/adk/runner"
	"google.golang.org/adk/session"

	"github.com/iyiolaakanbi/agrialert-go/agents"
)

const appName = "agrialert"

//go:embed templates/*
var templatesFS embed.FS

var tmpl *template.Template

func main() {
	_ = godotenv.Load()
	apiKey := os.Getenv("GOOGLE_API_KEY")
	if apiKey == "" {
		log.Fatal("GOOGLE_API_KEY environment variable is required. Get one at https://aistudio.google.com/apikey")
	}

	ctx := context.Background()

	rootAgent, err := agents.NewRootAgent(ctx, apiKey)
	if err != nil {
		log.Fatalf("Failed to create agent tree: %v", err)
	}

	sessionService := session.InMemoryService()

	adkRunner, err := runner.New(runner.Config{
		AppName:        appName,
		Agent:          rootAgent,
		SessionService: sessionService,
	})
	if err != nil {
		log.Fatalf("Failed to create runner: %v", err)
	}

	tmpl = template.Must(template.ParseFS(templatesFS, "templates/*.html"))

	http.HandleFunc("/", handleIndex)
	http.HandleFunc("/analyze", handleAnalyze(adkRunner, sessionService))

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	fmt.Printf("🌱 AgriAlert server running on http://localhost:%s\n", port)
	log.Fatal(http.ListenAndServe(":"+port, nil))
}

func handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := tmpl.ExecuteTemplate(w, "index.html", nil); err != nil {
		http.Error(w, "Template error", http.StatusInternalServerError)
		log.Printf("Template error: %v", err)
	}
}

type analyzeRequest struct {
	Query string `json:"query"`
}

type analyzeResponse struct {
	Query        string   `json:"query"`
	Report       string   `json:"report"`
	AgentsCalled []string `json:"agents_called"`
	TotalTimeMs  int64    `json:"total_time_ms"`
}

func handleAnalyze(adkRunner *runner.Runner, sessionService session.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}

		var req analyzeRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, `{"error":"Invalid JSON"}`, http.StatusBadRequest)
			return
		}
		if req.Query == "" {
			http.Error(w, `{"error":"No query provided"}`, http.StatusBadRequest)
			return
		}

		start := time.Now()

		// Create a new session for each request
		createResp, err := sessionService.Create(r.Context(), &session.CreateRequest{
			AppName: appName,
			UserID:  "demo_user",
		})
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		sess := createResp.Session

		// Run the agent tree via ADK runner
		msg := genai.NewContentFromText(req.Query, "user")

		var finalReport strings.Builder
		agentsCalled := []string{}
		seen := map[string]bool{}
		var lastErr error

		for event, err := range adkRunner.Run(r.Context(), "demo_user", sess.ID(), msg, agent.RunConfig{}) {
			if err != nil {
				log.Printf("Runner event error: %v", err)
				lastErr = err
				continue
			}
			if event == nil {
				continue
			}

			// Track which agents participated
			if event.Author != "" && event.Author != "user" && !seen[event.Author] {
				seen[event.Author] = true
				agentsCalled = append(agentsCalled, event.Author)
			}

			// Only collect the synthesizer's final response as the report
			if event.IsFinalResponse() && event.Author == "synthesizer_agent" && event.Content != nil {
				for _, part := range event.Content.Parts {
					if part.Text != "" {
						finalReport.WriteString(part.Text)
					}
				}
			}
		}

		if finalReport.Len() == 0 && lastErr != nil {
			writeError(w, http.StatusInternalServerError, lastErr.Error())
			return
		}

		resp := analyzeResponse{
			Query:        req.Query,
			Report:       finalReport.String(),
			AgentsCalled: agentsCalled,
			TotalTimeMs:  time.Since(start).Milliseconds(),
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	}
}

func writeError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}
