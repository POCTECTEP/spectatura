// Package metrics — общие метрики Prometheus для сервисов проекта.
//
// Две точки роста:
//   - Handler() — http.Handler с /metrics: для сервисов с уже живым
//     HTTP-сервером (api-gateway регистрирует ручку у себя в mux);
//   - Server(addr) — маленький HTTP-сервер только с /metrics: для сервисов
//     без своего сервера (консьюмеры audit-log, telegram-gateway).
//
// В экспозиции: стандартные go_/process-метрики, gauge
// spectatura_service_info{service=...} = 1 и прикладные метрики,
// зарегистрированные в Registry.
package metrics

import (
	"net/http"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Registry — общий реестр метрик. Прикладные метрики сервисов
// регистрируйте здесь (Registry.MustRegister(...)), чтобы они попали в /metrics.
var Registry = prometheus.NewRegistry()

// serviceInfo — постоянная 1 с меткой сервиса; удобна для алертов
// «сервис не поднимался» и для дашбордов.
var serviceInfo = prometheus.NewGaugeVec(
	prometheus.GaugeOpts{
		Namespace: "spectatura",
		Name:      "service_info",
		Help:      "Constant 1 with labels describing the service.",
	},
	[]string{"service"},
)

func init() {
	Registry.MustRegister(serviceInfo)
	Registry.MustRegister(collectors.NewGoCollector())
	Registry.MustRegister(collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))
}

// SetServiceInfo выставляет spectatura_service_info{service=name} = 1.
// Вызывается один раз при старте сервиса.
func SetServiceInfo(name string) {
	serviceInfo.WithLabelValues(name).Set(1)
}

// Handler возвращает http.Handler с метриками из Registry.
func Handler() http.Handler {
	return promhttp.HandlerFor(Registry, promhttp.HandlerOpts{})
}

// Server создаёт HTTP-сервер с единственной ручкой /metrics на addr —
// для сервисов, у которых нет своего HTTP-сервера.
func Server(addr string) *http.Server {
	mux := http.NewServeMux()
	mux.Handle("/metrics", Handler())
	return &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
}
