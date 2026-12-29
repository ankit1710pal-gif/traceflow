package main

import (
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	_ "github.com/lib/pq"
	"github.com/redis/go-redis/v9"
	ot "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	trace "go.opentelemetry.io/proto/otlp/trace/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"log"
	"net"
	"net/http"
	"os"
	"sync"
	"time"
)

type Span struct {
	Trace, ID, Parent, Service, Name string
	Start, Ms                        float64
	Failed                           bool
}
type Hub struct {
	ot.UnimplementedTraceServiceServer
	sync.RWMutex
	recent []Span
	db     *sql.DB
	queue  *redis.Client
}

func (h *Hub) save(ctx context.Context, data []byte) error {
	var batch []Span
	if err := json.Unmarshal(data, &batch); err != nil {
		return err
	}
	if h.db != nil {
		if _, err := h.db.ExecContext(ctx, "INSERT INTO batches(payload) VALUES ($1)", string(data)); err != nil {
			return err
		}
	}
	h.Lock()
	defer h.Unlock()
	h.recent = append(h.recent, batch...)
	if len(h.recent) > 3000 {
		h.recent = append([]Span{}, h.recent[len(h.recent)-3000:]...)
	}
	return nil
}
func (h *Hub) Export(ctx context.Context, r *ot.ExportTraceServiceRequest) (*ot.ExportTraceServiceResponse, error) {
	var batch []Span
	for _, rs := range r.ResourceSpans {
		service := "unknown"
		for _, a := range rs.GetResource().GetAttributes() {
			if a.Key == "service.name" {
				service = a.GetValue().GetStringValue()
			}
		}
		for _, scope := range rs.ScopeSpans {
			for _, s := range scope.Spans {
				if len(s.TraceId) != 16 || len(s.SpanId) != 8 || s.EndTimeUnixNano < s.StartTimeUnixNano {
					return nil, status.Error(codes.InvalidArgument, "invalid span")
				}
				batch = append(batch, Span{hex.EncodeToString(s.TraceId), hex.EncodeToString(s.SpanId), hex.EncodeToString(s.ParentSpanId), service, s.Name, float64(s.StartTimeUnixNano) / 1e6, float64(s.EndTimeUnixNano-s.StartTimeUnixNano) / 1e6, s.GetStatus().GetCode() == trace.Status_STATUS_CODE_ERROR})
			}
		}
	}
	if len(batch) > 0 {
		data, _ := json.Marshal(batch)
		var err error
		if h.queue != nil {
			err = h.queue.RPush(ctx, "traceflow:incoming", data).Err()
		} else {
			err = h.save(ctx, data)
		}
		if err != nil {
			return nil, status.Error(codes.Unavailable, "storage unavailable")
		}
	}
	return &ot.ExportTraceServiceResponse{}, nil
}
func (h *Hub) worker() {
	ctx := context.Background()
	for {
		b, e := h.queue.BLMove(ctx, "traceflow:incoming", "traceflow:pending", "LEFT", "RIGHT", 0).Result()
		if e != nil {
			log.Print(e)
			time.Sleep(time.Second)
			continue
		}
		h.finish(b)
	}
}
func (h *Hub) finish(b string) {
	ctx := context.Background()
	for {
		if e := h.save(ctx, []byte(b)); e == nil {
			break
		} else {
			log.Print(e)
			time.Sleep(time.Second)
		}
	}
	if err := h.queue.LRem(ctx, "traceflow:pending", 1, b).Err(); err != nil {
		log.Print(err)
	}
}
func (h *Hub) feed(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	h.RLock()
	rows := append([]Span{}, h.recent...)
	h.RUnlock()
	json.NewEncoder(w).Encode(rows)
}
func must(e error) {
	if e != nil {
		log.Fatal(e)
	}
}
func main() {
	ctx := context.Background()
	h := new(Hub)
	if url := os.Getenv("DATABASE_URL"); url != "" {
		db, e := sql.Open("postgres", url)
		must(e)
		_, e = db.Exec("CREATE TABLE IF NOT EXISTS batches(id bigserial primary key,payload jsonb NOT NULL)")
		must(e)
		rows, e := db.Query("SELECT payload FROM (SELECT * FROM batches ORDER BY id DESC LIMIT 100) t ORDER BY id")
		must(e)
		for rows.Next() {
			var data []byte
			must(rows.Scan(&data))
			must(h.save(ctx, data))
		}
		must(rows.Err())
		rows.Close()
		h.db = db
	}
	if addr := os.Getenv("REDIS_ADDR"); addr != "" {
		h.queue = redis.NewClient(&redis.Options{Addr: addr})
		pending, e := h.queue.LRange(ctx, "traceflow:pending", 0, -1).Result()
		must(e)
		for _, b := range pending {
			h.finish(b)
		}
		go h.worker()
	}
	host := os.Getenv("BIND_HOST")
	if host == "" {
		host = "127.0.0.1"
	}
	l, e := net.Listen("tcp", host+":4317")
	must(e)
	g := grpc.NewServer()
	ot.RegisterTraceServiceServer(g, h)
	go func() { must(g.Serve(l)) }()
	http.HandleFunc("GET /spans", h.feed)
	log.Print("OTLP gRPC :4317 | dashboard API :8090")
	srv := http.Server{Addr: host + ":8090", ReadHeaderTimeout: 5 * time.Second}
	if e := srv.ListenAndServe(); !errors.Is(e, http.ErrServerClosed) {
		must(e)
	}
}
