package mcp

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
)

// ServeStdio speaks newline-delimited JSON-RPC over stdio, the transport MCP
// clients spawn directly. It stops at EOF or the first write error.
func (s *Server) ServeStdio(r io.Reader, w io.Writer) error {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 64*1024), maxMessageSize)
	encoder := json.NewEncoder(w)
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		for _, resp := range s.Handle(line) {
			if err := encoder.Encode(resp); err != nil {
				return err
			}
		}
	}
	return scanner.Err()
}
