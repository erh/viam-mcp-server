# Module viam-mcp-server

Runs an embedded [Model Context Protocol](https://modelcontextprotocol.io) server as a Viam generic service. The MCP server lets an MCP-compatible client (an LLM agent, `claude`, etc.) drive a configured allow-list of components on the machine — both via a generic `do_command` and via per-method tools generated from each component's typed Go interface (e.g. `motor1__set_power`, `base1__move_straight`, `mysensor__readings`).

The server's lifecycle is tied to the service: it starts when the service is constructed and shuts down when the service is closed or reconfigured.

## Models

This module provides the following model(s):

- [`erh:viam-mcp-server:mcp-server`](erh_viam-mcp-server_mcp-server.md) — an MCP server exposed over streamable HTTP that controls a configured list of components.

## Tutorial

1. **Add the module to your machine.** In the Viam app, add `erh:viam-mcp-server` from the registry (or point at this repo).

2. **Configure the service.** Add a generic service using the `erh:viam-mcp-server:mcp-server` model with the components you want exposed:

   ```json
   {
     "components": ["motor1", "door1"],
     "address": ":8765"
   }
   ```

   Each name in `components` must be an existing component on the machine; it becomes a required dependency.

3. **Open the port.** Make sure `:8765` (or whatever you set) is reachable from wherever your MCP client runs. Verify with `nc -zv <machine-host> 8765`.

4. **Connect from Claude Code:**

   ```
   claude mcp add --transport http viam-mcp http://<machine-host>:8765
   ```

   Then `/mcp` inside Claude Code to load the tools.

5. **Use the tools.** Two flavors are available:
   - Typed per-method tools, named `<component>__<method>` — e.g. ask Claude *"set door1 to position 0"* and it'll call `door1__set_position`.
   - Generic `do_command` for anything not covered by a typed tool.

   `list_components` returns the names the server is exposing. See [the model doc](erh_viam-mcp-server_mcp-server.md) for the full per-type tool list.
