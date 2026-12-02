// Command loadtest measures realtime fan-out: it opens N websocket clients on a
// board and, from a single actor, moves one task via the REST API. Every client
// timestamps the TASK_MOVED broadcast it receives, so the report shows how long
// the room took to see a change (p50/p95/max) at that concurrency.
//
//	go run -buildvcs=false ./cmd/loadtest \
//	  -token "$TOKEN" -board 1 -task 5 -from 1 -to 2 -clients 50 -duration 20s
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
)

type envelope struct {
	Event   string          `json:"event"`
	Payload json.RawMessage `json:"payload"`
}

type movedPayload struct {
	ID uint `json:"id"`
}

type stats struct {
	mu        sync.Mutex
	latencies []float64
	messages  int64
	errors    int64
}

func (s *stats) record(ms float64) {
	s.mu.Lock()
	s.latencies = append(s.latencies, ms)
	s.mu.Unlock()
	atomic.AddInt64(&s.messages, 1)
}

func main() {
	var (
		base     = flag.String("base", "http://localhost:8080", "API base URL")
		token    = flag.String("token", "", "JWT of a board member (required)")
		boardID  = flag.Uint("board", 0, "board id (required)")
		taskID   = flag.Uint("task", 0, "task id to move (required)")
		fromCol  = flag.Uint("from", 0, "column id the task starts in (required)")
		toCol    = flag.Uint("to", 0, "column id the task is moved to (required)")
		clients  = flag.Int("clients", 50, "number of websocket clients")
		duration = flag.Duration("duration", 20*time.Second, "how long to generate load")
		interval = flag.Duration("interval", 150*time.Millisecond, "pause between moves")
	)
	flag.Parse()

	if *token == "" || *boardID == 0 || *taskID == 0 || *fromCol == 0 || *toCol == 0 {
		fmt.Fprintln(os.Stderr, "token, board, task, from and to are required")
		flag.Usage()
		os.Exit(2)
	}

	wsURL, err := websocketURL(*base, *boardID, *token)
	if err != nil {
		fmt.Fprintln(os.Stderr, "bad base url:", err)
		os.Exit(1)
	}

	var lastSend atomic.Int64
	st := &stats{}
	stop := make(chan struct{})

	var wg sync.WaitGroup
	connected := 0
	for i := 0; i < *clients; i++ {
		conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
		if err != nil {
			atomic.AddInt64(&st.errors, 1)
			continue
		}
		connected++
		wg.Add(1)
		go func(c *websocket.Conn) {
			defer wg.Done()
			defer c.Close()
			for {
				_ = c.SetReadDeadline(time.Now().Add(30 * time.Second))
				_, raw, err := c.ReadMessage()
				if err != nil {
					return
				}

				var env envelope
				if json.Unmarshal(raw, &env) != nil || env.Event != "TASK_MOVED" {
					continue
				}
				var payload movedPayload
				if json.Unmarshal(env.Payload, &payload) != nil || payload.ID != *taskID {
					continue
				}

				sent := lastSend.Load()
				if sent == 0 {
					continue
				}
				now := time.Now().UnixNano()
				if now > sent {
					st.record(float64(now-sent) / 1e6)
				}
			}
		}(conn)
	}

	if connected == 0 {
		fmt.Fprintln(os.Stderr, "no websocket client could connect (check token/board)")
		os.Exit(1)
	}

	fmt.Printf("clients : %d connected (%d failed)\n", connected, *clients-connected)
	fmt.Printf("board   : %d, task %d, columns %d <-> %d\n", *boardID, *taskID, *fromCol, *toCol)
	fmt.Printf("duration: %s, interval %s\n\n", *duration, *interval)

	deadline := time.Now().Add(*duration)
	client := &http.Client{Timeout: 10 * time.Second}
	moves, failures := 0, 0
	column := *fromCol
	position := 1000.0

	for time.Now().Before(deadline) {
		column, position = nextMove(column, *fromCol, *toCol, &position)
		body, _ := json.Marshal(map[string]any{
			"to_column_id": column,
			"new_position": position,
		})

		req, err := http.NewRequest(http.MethodPatch,
			strings.TrimRight(*base, "/")+fmt.Sprintf("/api/tasks/%d/move", *taskID),
			bytes.NewReader(body))
		if err != nil {
			failures++
			continue
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+*token)

		lastSend.Store(time.Now().UnixNano())
		res, err := client.Do(req)
		if err != nil {
			failures++
			time.Sleep(*interval)
			continue
		}
		_, _ = io.Copy(io.Discard, res.Body)
		res.Body.Close()
		if res.StatusCode != http.StatusOK {
			failures++
		}
		moves++
		time.Sleep(*interval)
	}

	close(stop)
	time.Sleep(500 * time.Millisecond) // let the last broadcasts land

	report(st, moves, failures, connected)
}

// nextMove alternates the target column and keeps positions increasing so the
// server never has to rebalance mid-benchmark.
func nextMove(current, from, to uint, position *float64) (uint, float64) {
	*position += 1000
	if current == from {
		return to, *position
	}
	return from, *position
}

func websocketURL(base string, boardID uint, token string) (string, error) {
	u, err := url.Parse(strings.TrimRight(base, "/"))
	if err != nil {
		return "", err
	}
	switch u.Scheme {
	case "http":
		u.Scheme = "ws"
	case "https":
		u.Scheme = "wss"
	default:
		return "", fmt.Errorf("unsupported scheme %q", u.Scheme)
	}
	u.Path = fmt.Sprintf("/ws/boards/%d", boardID)
	query := url.Values{}
	query.Set("token", token)
	u.RawQuery = query.Encode()
	return u.String(), nil
}

func report(st *stats, moves, failures, clients int) {
	st.mu.Lock()
	latencies := append([]float64(nil), st.latencies...)
	st.mu.Unlock()

	fmt.Printf("moves    : %d ok, %d failed\n", moves, failures)
	fmt.Printf("clients  : %d\n", clients)
	fmt.Printf("messages : %d received\n", st.messages)

	if len(latencies) == 0 {
		fmt.Println("latency  : no TASK_MOVED frames observed")
		return
	}

	sort.Float64s(latencies)
	sum := 0.0
	for _, v := range latencies {
		sum += v
	}
	p := func(q float64) float64 {
		idx := int(q*float64(len(latencies))) - 1
		if idx < 0 {
			idx = 0
		}
		if idx >= len(latencies) {
			idx = len(latencies) - 1
		}
		return latencies[idx]
	}

	fmt.Println("latency  (move sent -> frame received)")
	fmt.Printf("  samples: %d\n", len(latencies))
	fmt.Printf("  avg    : %.1f ms\n", sum/float64(len(latencies)))
	fmt.Printf("  p50    : %.1f ms\n", p(0.50))
	fmt.Printf("  p95    : %.1f ms\n", p(0.95))
	fmt.Printf("  max    : %.1f ms\n", latencies[len(latencies)-1])
	if moves > 0 {
		fmt.Printf("  fan-out: %.1f frames per move\n",
			float64(st.messages)/float64(moves))
	}
}
