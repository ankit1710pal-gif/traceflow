package main

import (
	"context"
	ot "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	t "go.opentelemetry.io/proto/otlp/trace/v1"
	"net/http/httptest"
	"testing"
)

func TestInvalid(tst *testing.T) {
	h := new(Hub)
	_, err := h.Export(context.Background(), &ot.ExportTraceServiceRequest{ResourceSpans: []*t.ResourceSpans{{ScopeSpans: []*t.ScopeSpans{{Spans: []*t.Span{{}}}}}}})
	if err == nil {
		tst.Fatal("accepted malformed span")
	}
	w := httptest.NewRecorder()
	h.feed(w, nil)
	if w.Body.String() != "[]\n" {
		tst.Fatal(w.Body.String())
	}
}
