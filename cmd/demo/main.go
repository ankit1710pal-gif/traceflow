package main

import (
	"context"
	"crypto/rand"
	ot "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	c "go.opentelemetry.io/proto/otlp/common/v1"
	r "go.opentelemetry.io/proto/otlp/resource/v1"
	t "go.opentelemetry.io/proto/otlp/trace/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"log"
	"os"
	"time"
)

func id(n int) []byte { b := make([]byte, n); rand.Read(b); return b }
func main() {
	addr := os.Getenv("COLLECTOR")
	if addr == "" {
		addr = "127.0.0.1:4317"
	}
	conn, e := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if e != nil {
		log.Fatal(e)
	}
	defer conn.Close()
	client := ot.NewTraceServiceClient(conn)
	for i := 0; i < 36; i++ {
		start := uint64(time.Now().Add(-time.Duration(37-i) * time.Second).UnixNano())
		req := new(ot.ExportTraceServiceRequest)
		tid := id(16)
		var parent []byte
		delay := 0
		if i%7 == 0 {
			delay = 510
		}
		for j, name := range []string{"gateway", "orders", "stock", "warehouse"} {
			offset := []int{0, 12, 34, 53}[j]
			duration := []int{123, 98, 63, 31}[j] + delay + i%11*4
			s := &t.Span{TraceId: tid, SpanId: id(8), ParentSpanId: parent, Name: []string{"POST /orders", "reserve", "lookup", "SELECT inventory"}[j], StartTimeUnixNano: start + uint64(offset)*1000000, EndTimeUnixNano: start + uint64(offset+duration)*1000000}
			if delay > 0 && j == 3 {
				s.Status = &t.Status{Code: t.Status_STATUS_CODE_ERROR}
			}
			parent = s.SpanId
			req.ResourceSpans = append(req.ResourceSpans, &t.ResourceSpans{Resource: &r.Resource{Attributes: []*c.KeyValue{{Key: "service.name", Value: &c.AnyValue{Value: &c.AnyValue_StringValue{StringValue: name}}}}}, ScopeSpans: []*t.ScopeSpans{{Spans: []*t.Span{s}}}})
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_, e := client.Export(ctx, req)
		cancel()
		if e != nil {
			log.Fatal(e)
		}
	}
	log.Print("sent 36 traces")
}
