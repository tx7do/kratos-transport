package mcp

import (
	"net/http"

	"github.com/mark3labs/mcp-go/server"
)

type ServerType string

type ServerOption func(o *Server)

const (
	ServerTypeSSE       ServerType = "SSE"
	ServerTypeHTTP      ServerType = "HTTP"
	ServerTypeStdio     ServerType = "STDIO"
	ServerTypeInProcess ServerType = "IN_PROCESS"
)

func WithServerName(name string) ServerOption {
	return func(s *Server) {
		s.serverName = name
	}
}

func WithServerVersion(version string) ServerOption {
	return func(s *Server) {
		s.serverVersion = version
	}
}

func WithMCPServerOptions(opts ...server.ServerOption) ServerOption {
	return func(s *Server) {
		s.mcpOpts = append(s.mcpOpts, opts...)
	}
}

func WithMCPServeType(serverType ServerType) ServerOption {
	return func(s *Server) {
		s.serverType = serverType
	}
}

func WithMCPServeAddress(addr string) ServerOption {
	return func(s *Server) {
		s.serverAddr = addr
	}
}

// WithMCPHTTPServerOptions 透传 StreamableHTTP 服务选项（如 WithHTTPContextFunc
// 鉴权注入、WithRecovery 等）。仅 ServerTypeHTTP 生效。
func WithMCPHTTPServerOptions(opts ...server.StreamableHTTPOption) ServerOption {
	return func(s *Server) {
		s.httpOpts = append(s.httpOpts, opts...)
	}
}

// WithMCPSSEServerOptions 透传 SSE 服务选项。仅 ServerTypeSSE 生效。
func WithMCPSSEServerOptions(opts ...server.SSEOption) ServerOption {
	return func(s *Server) {
		s.sseOpts = append(s.sseOpts, opts...)
	}
}

// HTTPMiddleware 标准 HTTP 中间件形态：包装 MCP 的 StreamableHTTP handler。
type HTTPMiddleware func(http.Handler) http.Handler

// WithHTTPMiddleware 挂载 HTTP 层中间件（鉴权/限流/审计），在请求进入 MCP
// 协议层之前完成拦截（可返回 401 等状态码）——WithHTTPContextFunc 只能注入
// 上下文、无法拒绝请求。可叠加，按传入顺序执行。仅 ServerTypeHTTP 生效。
func WithHTTPMiddleware(mw ...HTTPMiddleware) ServerOption {
	return func(s *Server) {
		s.httpMiddlewares = append(s.httpMiddlewares, mw...)
	}
}
