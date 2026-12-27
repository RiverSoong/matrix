GO      ?= go
VIVA    ?= viva
GOLANGCI_LINT ?= golangci-lint
# Keep in sync with the pinned version in .github/workflows/ci.yml.
LINT_VERSION  ?= v2.16.0
PKG     := ./cmd/matrix
BIN     := bin/matrix
SIGN_IDENTITY ?= -
ARCH          ?= $(shell $(GO) env GOARCH)
DARWIN_ARCH   ?= arm64
LINUX_ARCHES  ?= arm64 amd64
WINDOWS_ARCHES ?= amd64 arm64

.PHONY: help build run test vet fmt check lint headless package package-dmg package-linux package-linux-deb package-windows package-windows-nsis package-all mcp mcp-http clean

help: ## 显示可用的 make 目标
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk -F ':.*?## ' '{ printf "  %-21s %s\n", $$1, $$2 }'

build: ## 构建发布二进制到 bin/matrix
	@mkdir -p bin
	$(GO) build -o $(BIN) $(PKG)

run: ## 启动桌面应用
	$(GO) run $(PKG)

test: ## 运行全量 Go 测试
	$(GO) test ./... -count=1

vet: ## 运行 go vet
	$(GO) vet ./...

fmt: ## 格式化 Go 源码
	$(GO) fmt ./...

headless: ## 运行 Viva 无头冒烟与布局检查
	bash scripts/headless.sh

check: ## 完整检查：格式、vet、测试、无头冒烟
	@test -z "$$(gofmt -l .)" || { echo "gofmt needed:"; gofmt -l .; exit 1; }
	$(MAKE) vet test headless

lint: ## 运行 golangci-lint（配置见 .golangci.yml，CI 固定 $(LINT_VERSION)）
	$(GOLANGCI_LINT) config verify
	$(GOLANGCI_LINT) run
	$(GOLANGCI_LINT) fmt --diff

package: ## 打包 macOS dist/Matrix.app（默认 ad-hoc 签名，本机可用）
	$(VIVA) package --target darwin --arch $(DARWIN_ARCH) --format app --sign-identity $(SIGN_IDENTITY)

package-dmg: ## 打包 macOS dmg（默认 ad-hoc 签名，本机可用）
	$(VIVA) package --target darwin --arch $(DARWIN_ARCH) --format dmg --sign-identity $(SIGN_IDENTITY)

package-linux: ## 打包 Linux arm64/amd64 tar.gz（可用 LINUX_ARCHES 覆盖）
	@for arch in $(LINUX_ARCHES); do $(VIVA) package --target linux --arch $$arch --format tar.gz || exit 1; done

package-linux-deb: ## 打包 Linux deb（ARCH 指定架构）
	$(VIVA) package --target linux --arch $(ARCH) --format deb

package-windows: ## 打包 Windows amd64/arm64 zip（可用 WINDOWS_ARCHES 覆盖）
	@for arch in $(WINDOWS_ARCHES); do $(VIVA) package --target windows --arch $$arch --format zip || exit 1; done

package-windows-nsis: ## 打包 Windows NSIS 安装包（建议在 Linux/Windows 上执行）
	$(VIVA) package --target windows --arch $(ARCH) --format nsis

package-all: package package-linux package-windows ## 打包 macOS app + Linux/Windows 全架构

mcp: ## 以 stdio 模式启动 MCP 服务
	$(GO) run $(PKG) mcp

mcp-http: ## 以本机 HTTP 模式启动 MCP 服务
	$(GO) run $(PKG) mcp-http

clean: ## 清理构建与打包产物
	rm -rf bin dist build
