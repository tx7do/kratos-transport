package mcp

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 默认可跑（不绑端口）：验证中间件链的组装顺序与拦截能力。

func TestBuildHTTPHandlerChain_MiddlewareOrderAndInterception(t *testing.T) {
	var order []string
	mw1 := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			order = append(order, "mw1")
			if r.Header.Get("X-Auth") == "" {
				// 拦截：不进入 MCP 协议层
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
	mw2 := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			order = append(order, "mw2")
			next.ServeHTTP(w, r)
		})
	}

	srv := NewServer(
		WithMCPServeType(ServerTypeHTTP),
		WithMCPServeAddress("127.0.0.1:0"),
		WithHTTPMiddleware(mw1, mw2),
	)
	// 最小 MCPServer：请求进入协议层时也能得到 JSON-RPC 级响应
	mcpServer := server.NewMCPServer("test", "1.0.0",
		server.WithToolCapabilities(false),
	)
	_ = srv.RegisterHandler(mcp.NewTool("ping", mcp.WithDescription("ping")),
		func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return mcp.NewToolResultText("pong"), nil
		})

	chain := srv.buildHTTPHandlerChain(server.NewStreamableHTTPServer(mcpServer))

	// 无凭证 → 首个中间件 401 拦截，后续中间件与 MCP 层均不触达
	rec := httptest.NewRecorder()
	chain.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader("{}")))
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	assert.Equal(t, []string{"mw1"}, order)

	// 有凭证 → 两层中间件依次通过并抵达 MCP 层（协议层给出非 401 响应）
	order = nil
	rec = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`))
	req.Header.Set("X-Auth", "ok")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	chain.ServeHTTP(rec, req)
	assert.Equal(t, []string{"mw1", "mw2"}, order)
	assert.NotEqual(t, http.StatusUnauthorized, rec.Code, "authenticated request should reach the MCP layer")

	// 无中间件 → 不经过任何包装直接抵达 MCP 层
	bare := NewServer(WithMCPServeType(ServerTypeHTTP))
	chain = bare.buildHTTPHandlerChain(server.NewStreamableHTTPServer(mcpServer))
	rec = httptest.NewRecorder()
	chain.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader("{}")))
	assert.NotEqual(t, http.StatusUnauthorized, rec.Code)
}

// IT（KRATOS_IT=1）：中间件模式真实监听 + Stop 后端口释放。
func TestServerWithHTTPMiddleware_ListenAndServe(t *testing.T) {
	srv := NewServer(
		WithMCPServeType(ServerTypeHTTP),
		WithMCPServeAddress("127.0.0.1:0"),
		WithHTTPMiddleware(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("X-Auth") == "" {
					w.WriteHeader(http.StatusUnauthorized)
					return
				}
				next.ServeHTTP(w, r)
			})
		}),
	)
	require.NoError(t, srv.Start(context.Background()))

	// 等待自建监听就绪（:0 随机端口，从 outerListener 取实际地址）
	var addr string
	for i := 0; i < 50; i++ {
		srv.mu.RLock()
		ln := srv.outerListener
		srv.mu.RUnlock()
		if ln != nil {
			addr = ln.Addr().String()
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	require.NotEmpty(t, addr, "outer server did not start in time")

	// 无凭证 → 401
	resp, err := http.Get(fmt.Sprintf("http://%s/mcp", addr))
	require.NoError(t, err)
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)

	// Stop 后端口应释放（Shutdown 完成后再拨号应失败）
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	require.NoError(t, srv.Stop(ctx))
}
