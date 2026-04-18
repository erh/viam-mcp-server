# Module viam-mcp-server

Runs an embedded [Model Context Protocol](https://modelcontextprotocol.io) server as a Viam generic service. The MCP server lets an MCP-compatible client (an LLM agent, `claude`, etc.) drive a configured allow-list of components on the machine — both via a generic `do_command` and via per-method tools generated from each component's typed Go interface (e.g. `motor1__set_power`, `base1__move_straight`, `mysensor__readings`).

The server's lifecycle is tied to the service: it starts when the service is constructed and shuts down when the service is closed or reconfigured.

## Models

This module provides the following model(s):

- [`erh:viam-mcp-server:mcp-server`](erh_viam-mcp-server_mcp-server.md) — an MCP server exposed over streamable HTTP that controls a configured list of components.
