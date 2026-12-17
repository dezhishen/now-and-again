.PHONY: help dev dev-backend dev-frontend dev-firewall dev-cli \
        build build-backend build-cli build-frontend \
        test test-backend test-cli \
        lint lint-backend lint-frontend \
        db-reset db-seed \
        install install-cli \
	clean check-contracts check-plugin-isolation fix-dupes \
	        docker-build docker-up docker-down docker-logs \
	        docker-e2e-image docker-e2e-image-zh docker-e2e-headed docker-e2e-headed-zh docker-e2e-gpu docker-e2e-gpu-zh

E2E_IMAGE := now-and-again-e2e
E2E_IMAGE_ZH := now-and-again-e2e:zh
E2E_WORKSPACE := /workspace
E2E_BASE_CMD = docker run --rm -it \
	--name na-e2e \
	-v $(shell pwd):$(E2E_WORKSPACE) \
	-w $(E2E_WORKSPACE) \
	--shm-size=2g \
	--memory=4g \
	--ipc=host \
	-e CI=true \
	-e HOME=/tmp \
	-e NA_DATA_DIR=../data/e2e

# ─── Default ──────────────────────────────────────────────────────
.DEFAULT_GOAL := help

help: ## 显示所有可用目标
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) \
		| sort \
		| awk 'BEGIN {FS = ":.*?## "}; {printf "\033[36m%-24s\033[0m %s\n", $$1, $$2}'

# ─── Development ──────────────────────────────────────────────────

# 开发监听模式：默认 local（仅本机），NET=lan 时监听局域网。
# 注意：GNU make 参数使用变量赋值形式，例如 make dev NET=lan。
NET ?= local
PERMANENT ?= 0

ifeq ($(NET),lan)
        DEV_BIND_HOST := 0.0.0.0
        DEV_LAN_IP := $(shell ip -4 route get 1.1.1.1 2>/dev/null | awk '{for (i=1;i<=NF;i++) if ($$i=="src") {print $$(i+1); exit}}')
        DEV_LAN_IP := $(if $(DEV_LAN_IP),$(DEV_LAN_IP),$(shell ip -4 -o addr show scope global 2>/dev/null | awk '{split($$4,a,"/"); print a[1]; exit}'))
        DEV_DISPLAY_HOST := $(if $(DEV_LAN_IP),$(DEV_LAN_IP),localhost)
else ifeq ($(NET),local)
        DEV_BIND_HOST := 127.0.0.1
        DEV_DISPLAY_HOST := localhost
else
        $(error NET 必须是 local 或 lan，当前为 '$(NET)')
endif

ifeq ($(NET),lan)
        DEV_NET_HINT = echo "ℹ️  局域网模式：如端口不可达，请先执行 make dev-firewall"
else
        DEV_NET_HINT = true
endif

dev: ## 并行启动 backend + frontend（默认 NET=local；NET=lan 监听局域网）
	@echo "→ 清理残留进程..."
	@-fuser -k 8080/tcp 2>/dev/null || true
	@-fuser -k 5173/tcp 2>/dev/null || true
	@sleep 0.5
	@mkdir -p .dev
	@$(DEV_NET_HINT)
	@echo "→ Backend  http://$(DEV_DISPLAY_HOST):8080"
	@echo "→ Frontend http://$(DEV_DISPLAY_HOST):5173"
	@trap 'echo "→ 停止子进程..."; kill -TERM -$$BPID -$$FPID 2>/dev/null; wait 2>/dev/null; rm -f .dev/backend.pid .dev/frontend.pid; echo "→ 已停止"' INT TERM EXIT; \
		set -m; \
		(cd backend && NA_ADMIN_DEFAULT_PASSWORD=12345678 NA_DATA_DIR=../data NA_HOST=$(DEV_BIND_HOST) go run ./cmd/server) & BPID=$$!; \
		echo $$BPID > .dev/backend.pid; \
		(cd frontend && NA_DEV_HOST=$(DEV_BIND_HOST) pnpm run dev) & FPID=$$!; \
		echo $$FPID > .dev/frontend.pid; \
		echo "  Backend  PID: $$BPID"; \
		echo "  Frontend PID: $$FPID"; \
		wait

dev-backend: ## 启动后端开发服务器（默认 NET=local；NET=lan 监听局域网）
	@$(DEV_NET_HINT)
	@echo "→ Backend  http://$(DEV_DISPLAY_HOST):8080"
	@cd backend && NA_ADMIN_DEFAULT_PASSWORD=12345678 NA_DATA_DIR=../data NA_HOST=$(DEV_BIND_HOST) go run ./cmd/server

dev-frontend: ## 启动前端开发服务器（默认 NET=local；NET=lan 监听局域网）
	@$(DEV_NET_HINT)
	@echo "→ Frontend http://$(DEV_DISPLAY_HOST):5173"
	@cd frontend && NA_DEV_HOST=$(DEV_BIND_HOST) pnpm run dev

dev-firewall: ## 独立配置开发端口防火墙（PERMANENT=1 永久生效）
	@if command -v firewall-cmd >/dev/null 2>&1 && firewall-cmd --state >/dev/null 2>&1; then \
		if [ "$(PERMANENT)" = "1" ]; then \
			echo "→ 永久放行开发端口 5173/tcp 8080/tcp..."; \
			sudo firewall-cmd --permanent --add-port=5173/tcp --add-port=8080/tcp && sudo firewall-cmd --reload; \
		else \
			echo "→ 临时放行开发端口 5173/tcp 8080/tcp..."; \
			sudo firewall-cmd --add-port=5173/tcp --add-port=8080/tcp; \
			echo "  提示: 需要永久生效请执行 make dev-firewall PERMANENT=1"; \
		fi; \
	elif command -v ufw >/dev/null 2>&1 && ufw status 2>/dev/null | grep -q "Status: active"; then \
		echo "→ 使用 ufw 放行开发端口 5173/tcp 8080/tcp..."; \
		sudo ufw allow 5173/tcp && sudo ufw allow 8080/tcp; \
	else \
		echo "未检测到运行中的 firewalld/ufw，无需配置"; \
	fi

dev-cli: ## 编译并运行 CLI（参数通过 ARGS 传递，如 make dev-cli ARGS="task list --family-id xxx"）
	@cd cli && go run . $(ARGS)

# ─── Build ────────────────────────────────────────────────────────

build: build-frontend build-backend build-cli ## 构建全部（前端→后端→CLI，后端嵌入前端制品）

build-backend: ## 编译后端二进制 → backend/na-server（需先 build-frontend）
	@echo "Building backend..."
	@mkdir -p backend/internal/webui/dist
	@if [ -d frontend/dist ]; then \
		rm -rf backend/internal/webui/dist/* && \
		cp -r frontend/dist/* backend/internal/webui/dist/ && \
		echo "  → frontend/dist → backend/internal/webui/dist (embedded)"; \
	else \
		echo "  ⚠️  frontend/dist not found, building without embedded UI"; \
	fi
	@cd backend && CGO_ENABLED=0 go build -ldflags="-s -w -X github.com/dezhishen/now-and-again/backend/internal/handler.Version=$${VERSION:-dev}" -o na-server ./cmd/server
	@echo "  → backend/na-server"

build-cli: ## 编译 CLI 二进制 → cli/na（含 UPX 压缩）
	@echo "Building CLI..."
	@cd cli && CGO_ENABLED=0 go build -ldflags="-s -w -X github.com/dezhishen/now-and-again/cli/cmd.Version=$${VERSION:-dev}" -o na .
	@if command -v upx >/dev/null 2>&1; then \
		upx --best --lzma cli/na && echo "  → cli/na (UPX compressed)"; \
	else \
		echo "  → cli/na (UPX not installed, skip compression)"; \
	fi

build-frontend: ## 构建前端 → frontend/dist/
	@echo "Building frontend..."
	@cd frontend && pnpm install --frozen-lockfile && pnpm run build
	@echo "  → frontend/dist/"

install-cli: build-cli ## 安装 CLI 到 $GOPATH/bin 或 /usr/local/bin
	@if [ -w /usr/local/bin ]; then \
		cp cli/na /usr/local/bin/na && echo "→ /usr/local/bin/na"; \
	else \
		cp cli/na $(shell go env GOPATH)/bin/na && echo "→ $(shell go env GOPATH)/bin/na"; \
	fi

# ─── Test ─────────────────────────────────────────────────────────

test: test-backend test-cli ## 运行所有单元测试（不含集成测试）

test-all: test-backend test-cli test-cli-integration ## 运行全部测试（需后端运行）

test-backend: ## 运行 backend 单元测试（含 pkg/）
	@cd backend && go test ./... -count=1 -short

test-cli: ## 运行 CLI 单元测试
	@cd cli && go test ./... -count=1 -short

test-cli-integration: ## 运行 CLI 集成测试（需先启动后端）
	@curl -sf http://localhost:8080/api/system/status >/dev/null 2>&1 || (echo "❌ 后端未运行，请先执行 make dev-backend" && exit 1)
	@cd cli && go test ./tests/integration/... -count=1 -v -timeout 300s

test-e2e: ## 运行 E2E 浏览器自动化测试（需先 make dev 或单独启动服务）
	@echo "→ Installing E2E dependencies..."
	@cd frontend/e2e && pnpm install --frozen-lockfile
	@echo "→ Running Playwright tests (chromium)..."
	@cd frontend/e2e && pnpm exec playwright test --project=chromium

test-e2e-headed: ## 运行 E2E 测试（有头浏览器，便于调试）
	@cd frontend/e2e && pnpm install --frozen-lockfile
	@cd frontend/e2e && pnpm exec playwright test --headed --project=chromium

test-e2e-install: ## 安装 Playwright 浏览器
	@cd frontend/e2e && pnpm install --frozen-lockfile
	@cd frontend/e2e && pnpm exec playwright install chromium

screenshots: ## 生成教程截图（需先 make dev）
	@echo "→ 生成教程截图..."
	@cd frontend/e2e && pnpm install --frozen-lockfile
	@cd frontend/e2e && pnpm run screenshots
	@echo "→ 截图已输出到 doc/tutorial/images/"

docker-e2e-image: ## 构建通用 E2E 工具镜像（无项目代码）
	docker build -t $(E2E_IMAGE) -f Dockerfile.e2e .

docker-e2e-image-zh: ## 构建大陆镜像源 E2E 工具镜像（无项目代码）
	docker build -t $(E2E_IMAGE_ZH) -f Dockerfile.e2e.zh .

define E2E_HEADED_CMD
set -euo pipefail; \
server_log=/tmp/na-server.log; \
rm -f "$$server_log" && touch "$$server_log"; \
mkdir -p data/e2e; \
echo "━━━ 1/5 前端 ━━━"; \
NEED_FRONTEND=false; \
if [ ! -f frontend/dist/index.html ]; then NEED_FRONTEND=true; \
else \
  NEWEST_SRC=$$(find frontend/src -type f -newer frontend/dist/index.html 2>/dev/null | head -1); \
  if [ -n "$$NEWEST_SRC" ] || [ frontend/package.json -nt frontend/dist/index.html ]; then NEED_FRONTEND=true; fi; \
fi; \
if $$NEED_FRONTEND; then \
  echo "  重新构建前端..."; \
  cd frontend && pnpm install --frozen-lockfile && NA_STRIP_TEST_ATTRS=0 pnpm build; \
else \
  echo "  ✓ 前端未变化，跳过构建"; \
fi; \
echo "━━━ 2/5 嵌入前端 → 后端 ━━━"; \
cd $(E2E_WORKSPACE) && rm -rf backend/internal/webui/dist && mkdir -p backend/internal/webui/dist && cp -r frontend/dist/* backend/internal/webui/dist/; \
echo "━━━ 3/5 编译后端 ━━━"; \
NEED_BACKEND=false; \
if [ ! -f /tmp/na-server ]; then NEED_BACKEND=true; \
else \
  NEWEST_GO=$$(find backend -name '*.go' -newer /tmp/na-server 2>/dev/null | head -1); \
  if [ -n "$$NEWEST_GO" ] || [ backend/go.mod -nt /tmp/na-server ] || [ backend/go.sum -nt /tmp/na-server ]; then NEED_BACKEND=true; fi; \
fi; \
if $$NEED_BACKEND; then \
  echo "  重新编译后端..."; \
  cd backend && go mod download && go build -o /tmp/na-server ./cmd/server; \
else \
  echo "  ✓ 后端未变化，跳过编译"; \
fi; \
echo "━━━ 4/5 启动后端服务 ━━━"; \
(NA_ADMIN_DEFAULT_PASSWORD=12345678 NA_DATA_DIR=../data/e2e NA_SYNC_TEMPLATES_ON_STARTUP=false /tmp/na-server > "$$server_log" 2>&1) & \
server_pid=$$!; \
for i in $$(seq 1 20); do \
	if curl -fsS http://127.0.0.1:8080/api/system/status >/dev/null 2>&1; then echo " ✓ 后端就绪"; break; fi; \
	if ! kill -0 "$$server_pid" 2>/dev/null; then \
		echo " ✗ 后端异常退出，日志:"; \
		cat "$$server_log"; \
		exit 1; \
	fi; \
	sleep 3; \
done; \
if ! curl -fsS http://127.0.0.1:8080/api/system/status >/dev/null 2>&1; then \
	echo " ✗ 后端启动超时 (60s)，日志:"; \
	cat "$$server_log"; \
	exit 1; \
fi; \
echo "━━━ 5/5 运行 E2E 测试 ━━━"; \
cd $(E2E_WORKSPACE)/frontend/e2e && pnpm install --frozen-lockfile && e2e-display pnpm exec playwright test --project=chromium --headed --reporter=list; \
echo ""; \
echo "━━━ 测试完成 ━━━"; \
echo "  结果目录:  frontend/e2e/test-results/"; \
echo "  报告目录:  frontend/e2e/playwright-report/"; \
ls frontend/e2e/test-results/ 2>/dev/null | head -5 | awk '{print "    " $$0}' || echo "    (无结果文件)"
endef

docker-e2e-headed: docker-e2e-image ## 在容器内运行 headed E2E（自动检测 GPU/X11，降级 xvfb）
	$(E2E_BASE_CMD) \
		-e NA_RUN_AS=$(shell id -u):$(shell id -g) \
		$(E2E_IMAGE) bash -c '$(E2E_HEADED_CMD)'

docker-e2e-headed-zh: docker-e2e-image-zh ## 在容器内运行 headed E2E（大陆镜像源）
	$(E2E_BASE_CMD) \
		-e NA_RUN_AS=$(shell id -u):$(shell id -g) \
		$(E2E_IMAGE_ZH) bash -c '$(E2E_HEADED_CMD)'

docker-e2e-gpu: docker-e2e-image ## 在容器内运行 headed E2E（内部 Xorg + 直通 GPU /dev/dri）
	$(E2E_BASE_CMD) \
		--privileged \
		--device /dev/dri \
		-e NA_RUN_AS=$(shell id -u):$(shell id -g) \
		$(E2E_IMAGE) bash -c '$(E2E_HEADED_CMD)'

docker-e2e-gpu-zh: docker-e2e-image-zh ## 在容器内运行 headed E2E（国内镜像 + 内部 Xorg + GPU）
	$(E2E_BASE_CMD) \
		--privileged \
		--device /dev/dri \
		-e NA_RUN_AS=$(shell id -u):$(shell id -g) \
		$(E2E_IMAGE_ZH) bash -c '$(E2E_HEADED_CMD)'

# ─── Lint / Vet ───────────────────────────────────────────────────

lint: lint-backend lint-frontend ## 运行所有代码检查

lint-backend: ## Go vet backend + CLI
	@echo "→ vet backend/"
	@cd backend && go vet ./...
	@echo "→ vet cli/"
	@cd cli && go vet ./...

lint-frontend: ## TypeScript 类型检查
	@echo "→ vue-tsc"
	@cd frontend && pnpm exec vue-tsc --noEmit

fix-dupes: ## 自动修复 Go 文件中重复的 package 声明（VSCode 自动补全副作用）
	@for f in $$(find . -name '*.go' -not -path './.git/*'); do \
		count=$$(grep -c '^package ' "$$f" 2>/dev/null || echo 0); \
		if [ "$$count" -gt 1 ]; then \
			sed -i '1{/^package /d}' "$$f"; \
			echo "  fixed: $$f"; \
		fi; \
	done

check-contracts: fix-dupes ## 验证 backend 和 CLI 都实现了 contracts 接口（编译检查）
	@echo "→ Checking backend implements contracts..."
	@cd backend && go build ./... || (echo "❌ backend 编译失败 — 检查是否实现了所有 contracts 接口" && exit 1)
	@echo "  ✅ backend"
	@echo "→ Checking CLI implements contracts..."
	@cd cli && go build ./... || (echo "❌ CLI 编译失败 — 检查是否实现了所有 contracts 接口" && exit 1)
	@echo "  ✅ CLI"

check-plugin-isolation: ## 静态规则：主流程/插件边界隔离检查（禁止结构与具体 kind 泄漏）
	@./scripts/check_plugin_isolation.sh

# ─── Database ─────────────────────────────────────────────────────

db-reset: ## 删除 SQLite 数据库文件
	@rm -f data/*.db data/*.db-journal data/*.db-wal data/*.db-shm
	@echo "→ database removed"

db-seed: ## 仅运行种子数据（需先启动后端）
	@echo "Seed data is applied on server startup (AutoMigrate + Seed)."
	@echo "Simply restart the backend: make dev-backend"

# ─── Clean ────────────────────────────────────────────────────────

clean: ## 清理所有构建产物
	@echo "Cleaning..."
	@rm -f backend/na-server
	@rm -f cli/na
	@rm -rf frontend/dist/
	@rm -rf frontend/.vite/
	@rm -rf backend/internal/webui/dist/
	@rm -f backend/*.db backend/*.db-journal backend/*.db-wal backend/*.db-shm
	@echo "→ done"

# ─── Dependencies ─────────────────────────────────────────────────

deps: ## 安装所有依赖
	@echo "→ Go modules (backend)..."
	@cd backend && go mod tidy
	@echo "→ Go modules (CLI)..."
	@cd cli && go mod tidy
	@echo "→ pnpm (frontend)..."
	@cd frontend && pnpm install
	@echo "→ all dependencies ready"

# ─── CI ───────────────────────────────────────────────────────────

ci: deps check-contracts check-plugin-isolation lint test build ## CI 完整流水线
	@echo "→ CI passed ✅"

# ─── Docker ───────────────────────────────────────────────────────

docker-build: ## 构建 Docker 镜像
	docker build -t now-and-again .
	docker build -t now-and-again-cli -f cli/Dockerfile .

docker-build-zh: ## 构建 Docker 镜像
	docker build -t now-and-again . -f Dockerfile.zh
	docker build -t now-and-again-cli -f cli/Dockerfile.zh .

docker-up: ## 启动 docker-compose
	docker compose up -d

docker-down: ## 停止 docker-compose
	docker compose down

docker-logs: ## 查看 docker-compose 日志
	docker compose logs -f
