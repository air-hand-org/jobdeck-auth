package telemetry

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/baggage"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
)

func TestTracesEndpointEnablesHTTPPropagation(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", "http://127.0.0.1:4317")
	previousProvider := otel.GetTracerProvider()
	previousPropagator := otel.GetTextMapPropagator()
	t.Cleanup(func() {
		otel.SetTracerProvider(previousProvider)
		otel.SetTextMapPropagator(previousPropagator)
	})
	shutdown, err := Init(t.Context(), "auth")
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, shutdown(context.Background()))
	})

	// Record spans in memory while using the global propagator installed by Init.
	recorder := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	otel.SetTracerProvider(provider)
	t.Cleanup(func() {
		require.NoError(t, provider.Shutdown(context.Background()))
	})

	request := httptest.NewRequest(http.MethodPost, "/jobdeck.auth.v1.AuthService/ExchangeExternalToken", nil)
	request.Header.Set("traceparent", "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01")
	request.Header.Set("baggage", "test-key=test-value")
	var validSpanContext bool
	var baggageValue string
	mux := http.NewServeMux()
	mux.HandleFunc("/jobdeck.auth.v1.AuthService/ExchangeExternalToken", func(w http.ResponseWriter, r *http.Request) {
		validSpanContext = trace.SpanContextFromContext(r.Context()).IsValid()
		baggageValue = baggage.FromContext(r.Context()).Member("test-key").Value()
		w.WriteHeader(http.StatusOK)
	})
	otelhttp.NewHandler(mux, "auth").ServeHTTP(httptest.NewRecorder(), request)

	require.True(t, validSpanContext)
	require.Equal(t, "test-value", baggageValue)
	spans := recorder.Ended()
	require.Len(t, spans, 1)
	require.Equal(t, "4bf92f3577b34da6a3ce929d0e0e4736", spans[0].SpanContext().TraceID().String())
	require.Equal(t, "00f067aa0ba902b7", spans[0].Parent().SpanID().String())
	require.True(t, spans[0].Parent().IsRemote())
}
