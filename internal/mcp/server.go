// Package mcp exposes ship's release engine to AI assistants over the Model
// Context Protocol. Serve speaks newline-delimited JSON-RPC 2.0 on stdio and
// offers tools backed by the same config, doctor, version and release packages
// as the CLI.
package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
)

// Version is reported in serverInfo. The CLI sets it to its build version.
var Version = "dev"

// ProtocolVersion is answered when the client does not request one.
const ProtocolVersion = "2025-06-18"

const maxMessageSize = 4 << 20

// JSON-RPC error codes.
const (
	codeParseError     = -32700
	codeInvalidRequest = -32600
	codeMethodNotFound = -32601
)

type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// textContent is one MCP content block.
type textContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// toolResult is the MCP tools/call payload. Engine failures use IsError so the
// model can read the message and retry instead of breaking the session.
type toolResult struct {
	Content []textContent `json:"content"`
	IsError bool          `json:"isError"`
}

// Serve runs a stdio MCP server: newline-delimited JSON-RPC 2.0 from in,
// responses to out, until in reaches EOF. Nothing else is ever written to out.
func Serve(in io.Reader, out io.Writer) error {
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 64*1024), maxMessageSize)
	enc := json.NewEncoder(out)
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		var req request
		if err := json.Unmarshal(line, &req); err != nil {
			parseErr := response{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{Code: codeParseError, Message: "parse error: " + err.Error()}}
			if err := enc.Encode(parseErr); err != nil {
				return err
			}
			continue
		}
		// Notifications carry no id and never get a response.
		if req.ID == nil {
			continue
		}
		if err := enc.Encode(handle(req)); err != nil {
			return err
		}
	}
	return sc.Err()
}

func handle(req request) response {
	resp := response{JSONRPC: "2.0", ID: req.ID}
	if req.JSONRPC != "2.0" || req.Method == "" {
		resp.Error = &rpcError{Code: codeInvalidRequest, Message: "invalid request"}
		return resp
	}
	switch req.Method {
	case "initialize":
		resp.Result = map[string]any{
			"protocolVersion": negotiatedVersion(req.Params),
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "ship", "version": Version},
		}
	case "ping":
		resp.Result = map[string]any{}
	case "notifications/initialized":
		resp.Result = map[string]any{}
	case "tools/list":
		resp.Result = map[string]any{"tools": toolDefs()}
	case "tools/call":
		resp.Result = callTool(req.Params)
	default:
		resp.Error = &rpcError{Code: codeMethodNotFound, Message: "method not found: " + req.Method}
	}
	return resp
}

func negotiatedVersion(params json.RawMessage) string {
	var p struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	if len(params) > 0 {
		if err := json.Unmarshal(params, &p); err == nil && p.ProtocolVersion != "" {
			return p.ProtocolVersion
		}
	}
	return ProtocolVersion
}

func callTool(params json.RawMessage) toolResult {
	var p struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if len(params) > 0 {
		if err := json.Unmarshal(params, &p); err != nil {
			return toolError("invalid params: " + err.Error())
		}
	}
	tl, ok := lookupTool(p.Name)
	if !ok {
		return toolError(fmt.Sprintf("unknown tool %q", p.Name))
	}
	args := p.Arguments
	if len(args) == 0 {
		args = json.RawMessage("{}")
	}
	text, err := tl.run(context.Background(), args)
	if err != nil {
		return toolError(err.Error())
	}
	return toolResult{Content: []textContent{{Type: "text", Text: text}}}
}

func toolError(msg string) toolResult {
	return toolResult{Content: []textContent{{Type: "text", Text: msg}}, IsError: true}
}
