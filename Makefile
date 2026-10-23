# InvenTrack — perintah pengembangan sehari-hari.
# Backend memakai MySQL lokal secara default (lihat .env.example);
# timpa lewat environment, mis. DB_DSN=... make migrate

GO ?= go
export PATH := $(HOME)/go-dist/bin:$(PATH)

.PHONY: migrate migrate-down seed run-api run-web test build fmt

migrate: ## Terapkan migrasi skema yang belum jalan (MySQL)
	cd backend && $(GO) run ./cmd/migrate up

migrate-down: ## Turunkan satu versi skema
	cd backend && $(GO) run ./cmd/migrate down

seed: ## Isi data contoh kanonik (idempoten)
	cd backend && $(GO) run ./cmd/seed

run-api: ## Jalankan backend (migrasi otomatis saat start)
	cd backend && $(GO) run ./cmd/server

run-web: ## Jalankan frontend Next.js
	cd web && npm run dev

test: ## Uji unit backend + build semua
	cd backend && $(GO) build ./... && $(GO) vet ./... && $(GO) test ./...

build: ## Build biner backend & frontend
	cd backend && $(GO) build -o /tmp/inventrack-api ./cmd/server
	cd web && npm run build

fmt: ## Rapikan format Go
	cd backend && gofmt -w .
