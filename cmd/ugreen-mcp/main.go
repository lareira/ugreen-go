// Command ugreen-mcp is the MCP server for the UGOS Pro API.
//
// It serves tools named ugreen_<domain>_<action> over streamable HTTP on
// port 8080, configured via env vars (UGOS_HOST, UGOS_USER, UGOS_PASSWORD)
// with an optional UGOS_MCP_TOKEN bearer token. It is distributed as the
// Docker image ghcr.io/lareira/ugreen-mcp.
//
// This is scaffolding; the server lands with delivery slice S1+.
package main

import "fmt"

func main() {
	fmt.Println("ugreen-mcp: MCP server scaffolding in place; tools land with delivery slices S1+")
}
