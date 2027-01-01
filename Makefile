# Управление docker-compose стеком spectatura.
#
# Инфраструктура (INFRA) — kafka, БД, гараж и мониторинг: поднимается отдельно
# и живёт между перезапусками микросервисов.
# Микросервисы (SERVICES) — Go-сервисы из services/: их можно перезапускать
# точечно, не трогая инфраструктуру.

COMPOSE ?= docker compose

SERVICES := api-gateway telegram-gateway user-registration audit-log

INFRA := postgres clickhouse redis kafka \
	postgres-exporter redis-exporter kafka-exporter cadvisor \
	prometheus grafana alertmanager garage garage-webui

.PHONY: help infra dev micro-up micro-down down

help: ## этот список команд
	@grep -E '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*## "}; {printf "  make %-13s %s\n", $$1, $$2}'

infra: ## поднять инфраструктуру без микросервисов
	$(COMPOSE) up -d $(INFRA)

dev: infra ## поднять инфраструктуру и микросервисы с пересборкой (--build)
	$(COMPOSE) up -d --build $(SERVICES)

micro-up: ## поднять только микросервисы (образы как есть, без пересборки)
	$(COMPOSE) up -d $(SERVICES)

micro-down: ## остановить только микросервисы (инфраструктура продолжает работать)
	$(COMPOSE) stop $(SERVICES)

down: ## остановить и удалить всё: контейнеры и сеть
	$(COMPOSE) down
