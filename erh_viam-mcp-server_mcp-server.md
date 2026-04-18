# Model erh:viam-mcp-server:mcp-server

Runs an MCP (Model Context Protocol) server as a Viam generic service. Clients connect over streamable HTTP and can invoke tools to enumerate and `DoCommand` the components listed in the service config.

The MCP server starts when the service is constructed and stops when the service is closed or reconfigured.

## Configuration

```json
{
  "components": ["<component-name>", "..."],
  "address": ":8765"
}
```

### Attributes

| Name         | Type     | Inclusion | Description                                                                                            |
|--------------|----------|-----------|--------------------------------------------------------------------------------------------------------|
| `components` | []string | Required  | Short names of components the MCP server is allowed to control. Each becomes a required dependency.   |
| `address`    | string   | Optional  | Address the MCP HTTP endpoint binds to. Defaults to `:8765`.                                          |

### Example Configuration

```json
{
  "components": ["motor1", "sensor1"],
  "address": ":8765"
}
```

## MCP Tools

The server registers a generic pair plus one tool per typed method on each
configured component. Per-component tool names are prefixed with the
component's name and double underscores: `<component>__<method_snake_case>`.

### Generic tools

- `list_components` — lists configured component names.
- `do_command` — sends a `DoCommand` payload to a configured component.

### Per-component tools

The server inspects each configured component and registers tools for the
methods it supports. Names below are the suffix; prepend `<component>__`.

- Any `Sensor` (sensor, movementsensor, powersensor, etc.): `readings`.
- Any `Actuator` (motor, base, arm, gantry, gripper, servo, etc.): `stop`, `is_moving`.
- `motor`: `set_power`, `go_for`, `go_to`, `set_rpm`, `reset_zero_position`, `position`, `properties`, `is_powered`.
- `arm`: `end_position`, `move_to_position`, `move_to_joint_positions`, `joint_positions`.
- `base`: `move_straight`, `spin`, `set_power`, `set_velocity`, `properties`.
- `board`: `gpio_get`, `gpio_set`, `gpio_pwm`, `gpio_set_pwm`, `gpio_pwm_freq`, `gpio_set_pwm_freq`, `analog_read`, `analog_write`, `digital_interrupt_value`.
- `button`: `push`.
- `camera`: `properties`. Image and point cloud retrieval are not exposed —
  they return large binary payloads that most MCP clients can't consume.
- `encoder`: `position`, `reset_position`, `properties`.
- `gantry`: `position`, `move_to_position`, `lengths`, `home`.
- `gripper`: `open`, `grab`, `is_holding_something`.
- `input`: `controls`, `events`. `TriggerEvent` is not exposed.
- `movementsensor`: `position`, `linear_velocity`, `angular_velocity`, `linear_acceleration`, `compass_heading`, `orientation`, `properties`, `accuracy`.
- `posetracker`: `poses`.
- `powersensor`: `voltage`, `current`, `power`.
- `servo`: `move`, `position`.
- `switch`: `set_position`, `get_position`, `get_number_of_positions`.

Tool input/output schemas are derived from the Go method signatures (with
`extra map[string]interface{}` arguments dropped). Use `list_components` and
your MCP client's tool-listing facility to see the exact schemas at runtime.
