.PHONY: install dev-api dev-web build run test

install:
	cd backend && go mod download
	cd frontend && npm install

# Development: run these two in separate terminals, then open http://localhost:5173
dev-api:
	cd backend && GEEKI_DB=../data/geeki.db go run ./cmd/geeki

dev-web:
	cd frontend && npm run dev

build:
	cd frontend && npm run build
	cd backend && go build -o ../bin/geeki ./cmd/geeki

# Everything on one port: http://localhost:8080
run: build
	GEEKI_DB=data/geeki.db GEEKI_WEB_DIR=frontend/dist ./bin/geeki

test:
	cd backend && go vet ./... && go test ./...
