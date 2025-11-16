package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func main() {
	addr := ":8080"
	storagePath := "data/storage.json"

	logger := log.New(os.Stdout, "[links-checker] ", log.LstdFlags|log.Lmicroseconds)

	store, err := LoadStorage(storagePath)
	if err != nil {
		logger.Fatalf("failed to load storage: %v", err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("/links", makeCreateLinksHandler(logger, store))
	mux.HandleFunc("/report", makeReportHandler(logger, store))

	srv := &http.Server{
		Addr:         addr,
		Handler:      logMiddleware(logger, mux),
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 60 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// Запускаем сервер.
	go func() {
		logger.Printf("starting server on %s", addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Fatalf("server failed: %v", err)
		}
	}()

	// Ловим сигналы для graceful shutdown.
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)

	<-stop
	logger.Println("shutdown signal received")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		logger.Printf("server shutdown error: %v", err)
	}

	// На всякий случай финально сохраним состояние.
	if err := store.Save(); err != nil {
		logger.Printf("failed to save storage on shutdown: %v", err)
	}

	logger.Println("server stopped")
}

func makeCreateLinksHandler(logger *log.Logger, store *Storage) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		var req createLinksRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid json", http.StatusBadRequest)
			return
		}
		if len(req.Links) == 0 {
			http.Error(w, "links field must not be empty", http.StatusBadRequest)
			return
		}

		ctx := r.Context()

		links := make([]Link, 0, len(req.Links))
		for _, rawURL := range req.Links {
			u := strings.TrimSpace(rawURL)
			if u == "" {
				continue
			}
			// Простенький авто-дописыватель схемы.
			if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
				u = "http://" + u
			}

			link := checkLink(ctx, u)
			links = append(links, link)
		}

		if len(links) == 0 {
			http.Error(w, "no valid links provided", http.StatusBadRequest)
			return
		}

		batch, err := store.AddBatch(links)
		if err != nil {
			logger.Printf("failed to add batch: %v", err)
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}

		resp := createLinksResponse{
			LinksNum: batch.ID,
			Results:  batch.Links,
		}

		writeJSON(w, http.StatusOK, resp)
	}
}

func makeReportHandler(logger *log.Logger, store *Storage) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost && r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		var ids []int

		// Поддержим два варианта:
		// 1) POST c JSON {"links_num":[1,2,3]}
		// 2) GET /report?links_num=1,2,3
		if r.Method == http.MethodPost {
			var req reportRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, "invalid json", http.StatusBadRequest)
				return
			}
			if len(req.LinksNum) == 0 {
				http.Error(w, "links_num must not be empty", http.StatusBadRequest)
				return
			}
			ids = req.LinksNum
		} else {
			raw := r.URL.Query().Get("links_num")
			if raw == "" {
				http.Error(w, "links_num query param is required", http.StatusBadRequest)
				return
			}
			parts := strings.Split(raw, ",")
			for _, p := range parts {
				p = strings.TrimSpace(p)
				if p == "" {
					continue
				}
				id, err := strconv.Atoi(p)
				if err != nil {
					http.Error(w, "invalid links_num value: "+p, http.StatusBadRequest)
					return
				}
				ids = append(ids, id)
			}
			if len(ids) == 0 {
				http.Error(w, "no valid links_num provided", http.StatusBadRequest)
				return
			}
		}

		batches := store.GetBatches(ids)
		if len(batches) == 0 {
			http.Error(w, "no batches found for provided ids", http.StatusNotFound)
			return
		}

		pdfBytes, err := buildReportPDF(batches)
		if err != nil {
			logger.Printf("failed to build pdf: %v", err)
			http.Error(w, "failed to build pdf", http.StatusInternalServerError)
			return
		}

		// Отдаем PDF.
		w.Header().Set("Content-Type", "application/pdf")
		w.Header().Set("Content-Disposition", `attachment; filename="links_report.pdf"`)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(pdfBytes)
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func logMiddleware(logger *log.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rr := &responseRecorder{ResponseWriter: w, status: 200}
		next.ServeHTTP(rr, r)
		logger.Printf("%s %s %d %s", r.Method, r.URL.Path, rr.status, time.Since(start))
	})
}

type responseRecorder struct {
	http.ResponseWriter
	status int
}

func (rr *responseRecorder) WriteHeader(statusCode int) {
	rr.status = statusCode
	rr.ResponseWriter.WriteHeader(statusCode)
}
