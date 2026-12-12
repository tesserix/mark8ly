package observability

import (
	"context"

	"go.opentelemetry.io/otel/attribute"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

type privateExporter struct{ sdktrace.SpanExporter }
type privateSpan struct{ sdktrace.ReadOnlySpan }

// PrivateExporter removes personal payloads at the final trace disclosure boundary.
func PrivateExporter(exporter sdktrace.SpanExporter) sdktrace.SpanExporter {
	return privateExporter{SpanExporter: exporter}
}

func (p privateExporter) ExportSpans(ctx context.Context, spans []sdktrace.ReadOnlySpan) error {
	safe := make([]sdktrace.ReadOnlySpan, len(spans))
	for i, span := range spans {
		safe[i] = privateSpan{ReadOnlySpan: span}
	}
	return p.SpanExporter.ExportSpans(ctx, safe)
}

func (s privateSpan) Attributes() []attribute.KeyValue {
	var safe []attribute.KeyValue
	for _, a := range s.ReadOnlySpan.Attributes() {
		switch string(a.Key) {
		case "http.route", "http.status_code", "http.response.status_code", "http.request_content_length", "http.response_content_length", "http.request.body.size", "http.response.body.size", "network.protocol.version", "http.flavor":
			safe = append(safe, a)
		case "http.method", "http.request.method":
			switch a.Value.AsString() {
			case "GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS", "CONNECT", "TRACE":
				safe = append(safe, a)
			default:
				safe = append(safe, a.Key.String("OTHER"))
			}
		}
	}
	return safe
}

func (s privateSpan) Name() string {
	for _, a := range s.Attributes() {
		if string(a.Key) == "http.route" && a.Value.AsString() != "" {
			return a.Value.AsString()
		}
	}
	return "operation"
}

func (s privateSpan) Status() sdktrace.Status {
	status := s.ReadOnlySpan.Status()
	status.Description = ""
	return status
}

func (s privateSpan) SpanContext() trace.SpanContext {
	return s.ReadOnlySpan.SpanContext().WithTraceState(trace.TraceState{})
}

func (s privateSpan) Parent() trace.SpanContext {
	return s.ReadOnlySpan.Parent().WithTraceState(trace.TraceState{})
}

func (s privateSpan) Events() []sdktrace.Event {
	events := s.ReadOnlySpan.Events()
	safe := make([]sdktrace.Event, len(events))
	for i, event := range events {
		safe[i] = sdktrace.Event{Name: "event", Time: event.Time, DroppedAttributeCount: event.DroppedAttributeCount + len(event.Attributes)}
		if event.Name == "exception" {
			safe[i].Name = "exception"
		}
	}
	return safe
}

func (s privateSpan) Links() []sdktrace.Link {
	links := s.ReadOnlySpan.Links()
	safe := make([]sdktrace.Link, len(links))
	for i, link := range links {
		safe[i] = sdktrace.Link{SpanContext: link.SpanContext.WithTraceState(trace.TraceState{}), DroppedAttributeCount: link.DroppedAttributeCount + len(link.Attributes)}
	}
	return safe
}
