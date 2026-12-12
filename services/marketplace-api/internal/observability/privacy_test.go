package observability

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
)

func TestTraceExportOmitsPersonalAndExceptionPayloads(t *testing.T) {
	out := tracetest.NewInMemoryExporter()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSyncer(PrivateExporter(out)))
	t.Cleanup(func() { _ = provider.Shutdown(context.Background()) })
	state, err := trace.ParseTraceState("vendor=private-tracestate")
	if err != nil {
		t.Fatal(err)
	}
	parent := trace.NewSpanContext(trace.SpanContextConfig{TraceID: trace.TraceID{1}, SpanID: trace.SpanID{1}, TraceState: state, TraceFlags: trace.FlagsSampled})
	ctx := trace.ContextWithRemoteSpanContext(context.Background(), parent)
	_, span := provider.Tracer("test").Start(ctx, "alice@example.test", trace.WithAttributes(
		attribute.String("http.route", "/people/:email"), attribute.String("http.request.method", "GET"),
		attribute.String("url.full", "https://example.test/alice@example.test?token=private-key"),
		attribute.String("http.target", "/alice@example.test"), attribute.String("client.address", "198.51.100.1"),
		attribute.String("user.email", "alice@example.test")))
	span.RecordError(errors.New("private-provider-response"))
	span.AddEvent("private-event-name", trace.WithAttributes(attribute.String("email", "alice@example.test")))
	span.SetStatus(codes.Error, "private-status-message")
	span.SetAttributes(attribute.Int("http.response.status_code", 503))
	span.End()
	spans := out.GetSpans()
	if len(spans) != 1 {
		t.Fatal("missing exported trace")
	}
	data, err := json.Marshal(spans)
	if err != nil {
		t.Fatal(err)
	}
	for _, private := range []string{"alice@example.test", "private-key", "198.51.100.1", "private-provider-response", "private-event-name", "private-status-message", "private-tracestate"} {
		if strings.Contains(string(data), private) {
			t.Error("trace export leaked private fixture")
		}
	}
	if spans[0].Name != "/people/:email" || spans[0].Status.Code != codes.Error || !strings.Contains(string(data), "503") {
		t.Error("trace lost route or failure diagnostics")
	}
}
