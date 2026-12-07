// Command gochat is a throwaway spike: can a whole Go HTTP server on Vercel
// stream a chat turn? Step 0 only checks the platform: events arrive spaced
// (no buffering), a stream lives past 300 s, and a client disconnect cancels
// the request context. Never merged; see README.md.
package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"time"
)

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintln(w, "ok")
	})
	mux.HandleFunc("GET /stream", stream)
	mux.HandleFunc("POST /api/chat", chat)
	mux.HandleFunc("POST /api/chat/turns/{turn}/stop", stop)
	log.Printf("listening on :%s, instance %s", port, instance)
	log.Fatal(http.ListenAndServe(":"+port, mux))
}

// stream sends one SSE event every interval for the given number of seconds.
// Query: seconds (default 10, max 900), ms (interval, default 250, min 50),
// id (a label so the logs can be matched to a client run).
func stream(w http.ResponseWriter, r *http.Request) {
	seconds := intParam(r, "seconds", 10, 1, 900)
	interval := time.Duration(intParam(r, "ms", 250, 50, 60000)) * time.Millisecond
	id := r.URL.Query().Get("id")
	if len(id) > 32 {
		id = id[:32]
	}

	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	start := time.Now()
	deadline := start.Add(time.Duration(seconds) * time.Second)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	log.Printf("stream id=%q start seconds=%d interval=%s", id, seconds, interval)

	ctx := r.Context()
	seq := 0
	lastLog := start
	for {
		select {
		case <-ctx.Done():
			log.Printf("stream id=%q cancelled after %s, %d events: %v", id, time.Since(start).Round(time.Millisecond), seq, ctx.Err())
			return
		case now := <-ticker.C:
			seq++
			if _, err := fmt.Fprintf(w, "data: {\"seq\":%d,\"elapsed_ms\":%d}\n\n", seq, now.Sub(start).Milliseconds()); err != nil {
				log.Printf("stream id=%q write failed after %s, %d events: %v", id, time.Since(start).Round(time.Millisecond), seq, err)
				return
			}
			flusher.Flush()
			if now.Sub(lastLog) >= 30*time.Second {
				log.Printf("stream id=%q alive %s, %d events", id, now.Sub(start).Round(time.Second), seq)
				lastLog = now
			}
			if now.After(deadline) {
				fmt.Fprint(w, "data: [DONE]\n\n")
				flusher.Flush()
				log.Printf("stream id=%q done after %s, %d events", id, time.Since(start).Round(time.Millisecond), seq)
				return
			}
		}
	}
}

func intParam(r *http.Request, name string, def, lo, hi int) int {
	v, err := strconv.Atoi(r.URL.Query().Get(name))
	if err != nil {
		return def
	}
	return max(lo, min(hi, v))
}
