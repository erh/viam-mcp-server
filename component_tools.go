package viammcpserver

import (
	"context"
	"regexp"
	"time"

	"github.com/golang/geo/r3"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.viam.com/rdk/components/arm"
	"go.viam.com/rdk/components/base"
	"go.viam.com/rdk/components/board"
	"go.viam.com/rdk/components/button"
	"go.viam.com/rdk/components/camera"
	"go.viam.com/rdk/components/encoder"
	"go.viam.com/rdk/components/gantry"
	"go.viam.com/rdk/components/gripper"
	"go.viam.com/rdk/components/input"
	"go.viam.com/rdk/components/motor"
	"go.viam.com/rdk/components/movementsensor"
	"go.viam.com/rdk/components/posetracker"
	"go.viam.com/rdk/components/powersensor"
	viamswitch "go.viam.com/rdk/components/switch"
	"go.viam.com/rdk/components/servo"
	"go.viam.com/rdk/resource"
	"go.viam.com/rdk/spatialmath"
)

var nameSanitizer = regexp.MustCompile(`[^a-zA-Z0-9_-]`)

func sanitizeToolName(s string) string {
	return nameSanitizer.ReplaceAllString(s, "_")
}

// registerComponentTools inspects r and registers every typed method it
// supports as its own MCP tool, prefixed with the component's name.
func registerComponentTools(srv *mcp.Server, name string, r resource.Resource) {
	prefix := sanitizeToolName(name) + "__"

	// Type-specific tools first so users see the rich surface in tool listings.
	if m, ok := r.(motor.Motor); ok {
		registerMotorTools(srv, prefix, m)
	}
	if a, ok := r.(arm.Arm); ok {
		registerArmTools(srv, prefix, a)
	}
	if b, ok := r.(base.Base); ok {
		registerBaseTools(srv, prefix, b)
	}
	if b, ok := r.(board.Board); ok {
		registerBoardTools(srv, prefix, b)
	}
	if b, ok := r.(button.Button); ok {
		registerButtonTools(srv, prefix, b)
	}
	if c, ok := r.(camera.Camera); ok {
		registerCameraTools(srv, prefix, c)
	}
	if e, ok := r.(encoder.Encoder); ok {
		registerEncoderTools(srv, prefix, e)
	}
	if g, ok := r.(gantry.Gantry); ok {
		registerGantryTools(srv, prefix, g)
	}
	if g, ok := r.(gripper.Gripper); ok {
		registerGripperTools(srv, prefix, g)
	}
	if c, ok := r.(input.Controller); ok {
		registerInputTools(srv, prefix, c)
	}
	if ms, ok := r.(movementsensor.MovementSensor); ok {
		registerMovementSensorTools(srv, prefix, ms)
	}
	if pt, ok := r.(posetracker.PoseTracker); ok {
		registerPoseTrackerTools(srv, prefix, pt)
	}
	if ps, ok := r.(powersensor.PowerSensor); ok {
		registerPowerSensorTools(srv, prefix, ps)
	}
	if sv, ok := r.(servo.Servo); ok {
		registerServoTools(srv, prefix, sv)
	}
	if sw, ok := r.(viamswitch.Switch); ok {
		registerSwitchTools(srv, prefix, sw)
	}

	// Generic capabilities — registered after specific ones so the embedded
	// methods (Readings, Stop, IsMoving) show up uniformly across types.
	if s, ok := r.(resource.Sensor); ok {
		registerSensorTools(srv, prefix, s)
	}
	if a, ok := r.(resource.Actuator); ok {
		registerActuatorTools(srv, prefix, a)
	}
}

// --------- helpers ---------

type emptyIn struct{}
type okOut struct {
	OK bool `json:"ok"`
}

func addTool[I, O any](srv *mcp.Server, name, desc string, fn func(context.Context, I) (O, error)) {
	mcp.AddTool(srv, &mcp.Tool{Name: name, Description: desc},
		func(ctx context.Context, _ *mcp.CallToolRequest, in I) (*mcp.CallToolResult, O, error) {
			out, err := fn(ctx, in)
			return nil, out, err
		})
}

func addVoid[I any](srv *mcp.Server, name, desc string, fn func(context.Context, I) error) {
	addTool(srv, name, desc, func(ctx context.Context, in I) (okOut, error) {
		if err := fn(ctx, in); err != nil {
			return okOut{}, err
		}
		return okOut{OK: true}, nil
	})
}

// --------- generic capabilities ---------

type readingsOut struct {
	Readings map[string]any `json:"readings"`
}

func registerSensorTools(srv *mcp.Server, prefix string, s resource.Sensor) {
	addTool(srv, prefix+"readings", "Get sensor readings",
		func(ctx context.Context, _ emptyIn) (readingsOut, error) {
			r, err := s.Readings(ctx, nil)
			return readingsOut{Readings: r}, err
		})
}

type isMovingOut struct {
	IsMoving bool `json:"is_moving"`
}

func registerActuatorTools(srv *mcp.Server, prefix string, a resource.Actuator) {
	addVoid(srv, prefix+"stop", "Stop the component",
		func(ctx context.Context, _ emptyIn) error {
			return a.Stop(ctx, nil)
		})
	addTool(srv, prefix+"is_moving", "Report whether the component is moving",
		func(ctx context.Context, _ emptyIn) (isMovingOut, error) {
			m, err := a.IsMoving(ctx)
			return isMovingOut{IsMoving: m}, err
		})
}

// --------- motor ---------

func registerMotorTools(srv *mcp.Server, prefix string, m motor.Motor) {
	type setPowerIn struct {
		PowerPct float64 `json:"power_pct" jsonschema:"Fractional power between -1 and 1"`
	}
	addVoid(srv, prefix+"set_power", "Set motor power as fraction between -1 and 1",
		func(ctx context.Context, in setPowerIn) error {
			return m.SetPower(ctx, in.PowerPct, nil)
		})

	type goForIn struct {
		RPM         float64 `json:"rpm"`
		Revolutions float64 `json:"revolutions"`
	}
	addVoid(srv, prefix+"go_for", "Spin motor for N revolutions at given RPM",
		func(ctx context.Context, in goForIn) error {
			return m.GoFor(ctx, in.RPM, in.Revolutions, nil)
		})

	type goToIn struct {
		RPM      float64 `json:"rpm"`
		Position float64 `json:"position_revolutions"`
	}
	addVoid(srv, prefix+"go_to", "Move motor to a target position in revolutions",
		func(ctx context.Context, in goToIn) error {
			return m.GoTo(ctx, in.RPM, in.Position, nil)
		})

	type setRPMIn struct {
		RPM float64 `json:"rpm"`
	}
	addVoid(srv, prefix+"set_rpm", "Spin motor at the given RPM indefinitely",
		func(ctx context.Context, in setRPMIn) error {
			return m.SetRPM(ctx, in.RPM, nil)
		})

	type resetZeroIn struct {
		Offset float64 `json:"offset"`
	}
	addVoid(srv, prefix+"reset_zero_position", "Set the motor's current position to zero plus the offset",
		func(ctx context.Context, in resetZeroIn) error {
			return m.ResetZeroPosition(ctx, in.Offset, nil)
		})

	type positionOut struct {
		PositionRevolutions float64 `json:"position_revolutions"`
	}
	addTool(srv, prefix+"position", "Get the motor's current position in revolutions",
		func(ctx context.Context, _ emptyIn) (positionOut, error) {
			p, err := m.Position(ctx, nil)
			return positionOut{PositionRevolutions: p}, err
		})

	addTool(srv, prefix+"properties", "Get motor properties",
		func(ctx context.Context, _ emptyIn) (motor.Properties, error) {
			return m.Properties(ctx, nil)
		})

	type isPoweredOut struct {
		IsPowered bool    `json:"is_powered"`
		PowerPct  float64 `json:"power_pct"`
	}
	addTool(srv, prefix+"is_powered", "Report whether the motor is powered and at what percent",
		func(ctx context.Context, _ emptyIn) (isPoweredOut, error) {
			on, p, err := m.IsPowered(ctx, nil)
			return isPoweredOut{IsPowered: on, PowerPct: p}, err
		})
}

// --------- arm ---------

type pose struct {
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	Z     float64 `json:"z"`
	OX    float64 `json:"o_x"`
	OY    float64 `json:"o_y"`
	OZ    float64 `json:"o_z"`
	Theta float64 `json:"theta"`
}

func poseFromSpatial(p spatialmath.Pose) pose {
	pt := p.Point()
	ov := p.Orientation().OrientationVectorDegrees()
	return pose{X: pt.X, Y: pt.Y, Z: pt.Z, OX: ov.OX, OY: ov.OY, OZ: ov.OZ, Theta: ov.Theta}
}

func spatialFromPose(p pose) spatialmath.Pose {
	return spatialmath.NewPose(
		r3.Vector{X: p.X, Y: p.Y, Z: p.Z},
		&spatialmath.OrientationVectorDegrees{OX: p.OX, OY: p.OY, OZ: p.OZ, Theta: p.Theta},
	)
}

func registerArmTools(srv *mcp.Server, prefix string, a arm.Arm) {
	addTool(srv, prefix+"end_position", "Get the arm's end-effector pose (mm + orientation vector in degrees)",
		func(ctx context.Context, _ emptyIn) (pose, error) {
			p, err := a.EndPosition(ctx, nil)
			if err != nil {
				return pose{}, err
			}
			return poseFromSpatial(p), nil
		})

	addVoid(srv, prefix+"move_to_position", "Move the arm's end effector to a pose",
		func(ctx context.Context, in pose) error {
			return a.MoveToPosition(ctx, spatialFromPose(in), nil)
		})

	type jointPositionsIn struct {
		Positions []float64 `json:"positions"`
	}
	addVoid(srv, prefix+"move_to_joint_positions", "Move the arm to the given joint positions",
		func(ctx context.Context, in jointPositionsIn) error {
			return a.MoveToJointPositions(ctx, in.Positions, nil)
		})

	type jointPositionsOut struct {
		Positions []float64 `json:"positions"`
	}
	addTool(srv, prefix+"joint_positions", "Get the arm's current joint positions",
		func(ctx context.Context, _ emptyIn) (jointPositionsOut, error) {
			p, err := a.JointPositions(ctx, nil)
			return jointPositionsOut{Positions: p}, err
		})
}

// --------- base ---------

func registerBaseTools(srv *mcp.Server, prefix string, b base.Base) {
	type moveStraightIn struct {
		DistanceMm int     `json:"distance_mm"`
		MmPerSec   float64 `json:"mm_per_sec"`
	}
	addVoid(srv, prefix+"move_straight", "Drive the base straight",
		func(ctx context.Context, in moveStraightIn) error {
			return b.MoveStraight(ctx, in.DistanceMm, in.MmPerSec, nil)
		})

	type spinIn struct {
		AngleDeg   float64 `json:"angle_deg"`
		DegsPerSec float64 `json:"degs_per_sec"`
	}
	addVoid(srv, prefix+"spin", "Spin the base in place",
		func(ctx context.Context, in spinIn) error {
			return b.Spin(ctx, in.AngleDeg, in.DegsPerSec, nil)
		})

	type baseVecIn struct {
		LinearX  float64 `json:"linear_x"`
		LinearY  float64 `json:"linear_y"`
		LinearZ  float64 `json:"linear_z"`
		AngularX float64 `json:"angular_x"`
		AngularY float64 `json:"angular_y"`
		AngularZ float64 `json:"angular_z"`
	}
	toVec := func(in baseVecIn) (r3.Vector, r3.Vector) {
		return r3.Vector{X: in.LinearX, Y: in.LinearY, Z: in.LinearZ},
			r3.Vector{X: in.AngularX, Y: in.AngularY, Z: in.AngularZ}
	}
	addVoid(srv, prefix+"set_power", "Set base linear and angular power as 3D vectors in [-1,1]",
		func(ctx context.Context, in baseVecIn) error {
			lin, ang := toVec(in)
			return b.SetPower(ctx, lin, ang, nil)
		})
	addVoid(srv, prefix+"set_velocity", "Set base linear (mm/s) and angular (deg/s) velocity vectors",
		func(ctx context.Context, in baseVecIn) error {
			lin, ang := toVec(in)
			return b.SetVelocity(ctx, lin, ang, nil)
		})

	addTool(srv, prefix+"properties", "Get base properties (turning radius, width, wheel circumference)",
		func(ctx context.Context, _ emptyIn) (base.Properties, error) {
			return b.Properties(ctx, nil)
		})
}

// --------- board ---------

func registerBoardTools(srv *mcp.Server, prefix string, b board.Board) {
	type pinIn struct {
		Pin string `json:"pin"`
	}

	addTool(srv, prefix+"gpio_get", "Read a GPIO pin's high/low state",
		func(ctx context.Context, in pinIn) (struct {
			High bool `json:"high"`
		}, error) {
			p, err := b.GPIOPinByName(in.Pin)
			if err != nil {
				return struct {
					High bool `json:"high"`
				}{}, err
			}
			h, err := p.Get(ctx, nil)
			return struct {
				High bool `json:"high"`
			}{High: h}, err
		})

	type gpioSetIn struct {
		Pin  string `json:"pin"`
		High bool   `json:"high"`
	}
	addVoid(srv, prefix+"gpio_set", "Set a GPIO pin high or low",
		func(ctx context.Context, in gpioSetIn) error {
			p, err := b.GPIOPinByName(in.Pin)
			if err != nil {
				return err
			}
			return p.Set(ctx, in.High, nil)
		})

	addTool(srv, prefix+"gpio_pwm", "Read the PWM duty cycle of a GPIO pin",
		func(ctx context.Context, in pinIn) (struct {
			DutyCyclePct float64 `json:"duty_cycle_pct"`
		}, error) {
			p, err := b.GPIOPinByName(in.Pin)
			if err != nil {
				return struct {
					DutyCyclePct float64 `json:"duty_cycle_pct"`
				}{}, err
			}
			d, err := p.PWM(ctx, nil)
			return struct {
				DutyCyclePct float64 `json:"duty_cycle_pct"`
			}{DutyCyclePct: d}, err
		})

	type setPWMIn struct {
		Pin          string  `json:"pin"`
		DutyCyclePct float64 `json:"duty_cycle_pct"`
	}
	addVoid(srv, prefix+"gpio_set_pwm", "Set the PWM duty cycle of a GPIO pin (0-1)",
		func(ctx context.Context, in setPWMIn) error {
			p, err := b.GPIOPinByName(in.Pin)
			if err != nil {
				return err
			}
			return p.SetPWM(ctx, in.DutyCyclePct, nil)
		})

	addTool(srv, prefix+"gpio_pwm_freq", "Get the PWM frequency of a GPIO pin in Hz",
		func(ctx context.Context, in pinIn) (struct {
			FreqHz uint `json:"freq_hz"`
		}, error) {
			p, err := b.GPIOPinByName(in.Pin)
			if err != nil {
				return struct {
					FreqHz uint `json:"freq_hz"`
				}{}, err
			}
			f, err := p.PWMFreq(ctx, nil)
			return struct {
				FreqHz uint `json:"freq_hz"`
			}{FreqHz: f}, err
		})

	type setPWMFreqIn struct {
		Pin    string `json:"pin"`
		FreqHz uint   `json:"freq_hz"`
	}
	addVoid(srv, prefix+"gpio_set_pwm_freq", "Set the PWM frequency of a GPIO pin in Hz",
		func(ctx context.Context, in setPWMFreqIn) error {
			p, err := b.GPIOPinByName(in.Pin)
			if err != nil {
				return err
			}
			return p.SetPWMFreq(ctx, in.FreqHz, nil)
		})

	type analogIn struct {
		Name string `json:"name"`
	}
	addTool(srv, prefix+"analog_read", "Read the value of an analog pin by name",
		func(ctx context.Context, in analogIn) (board.AnalogValue, error) {
			p, err := b.AnalogByName(in.Name)
			if err != nil {
				return board.AnalogValue{}, err
			}
			return p.Read(ctx, nil)
		})

	type analogWriteIn struct {
		Name  string `json:"name"`
		Value int    `json:"value"`
	}
	addVoid(srv, prefix+"analog_write", "Write a value to an analog pin",
		func(ctx context.Context, in analogWriteIn) error {
			p, err := b.AnalogByName(in.Name)
			if err != nil {
				return err
			}
			return p.Write(ctx, in.Value, nil)
		})

	type interruptIn struct {
		Name string `json:"name"`
	}
	addTool(srv, prefix+"digital_interrupt_value", "Get the current value of a digital interrupt",
		func(ctx context.Context, in interruptIn) (struct {
			Value int64 `json:"value"`
		}, error) {
			di, err := b.DigitalInterruptByName(in.Name)
			if err != nil {
				return struct {
					Value int64 `json:"value"`
				}{}, err
			}
			v, err := di.Value(ctx, nil)
			return struct {
				Value int64 `json:"value"`
			}{Value: v}, err
		})
}

// --------- button ---------

func registerButtonTools(srv *mcp.Server, prefix string, b button.Button) {
	addVoid(srv, prefix+"push", "Push the button",
		func(ctx context.Context, _ emptyIn) error {
			return b.Push(ctx, nil)
		})
}

// --------- camera ---------

func registerCameraTools(srv *mcp.Server, prefix string, c camera.Camera) {
	addTool(srv, prefix+"properties", "Get camera properties (intrinsics, distortion, supports_pcd)",
		func(ctx context.Context, _ emptyIn) (camera.Properties, error) {
			return c.Properties(ctx)
		})
	// Image bytes and point clouds intentionally omitted — they're large and
	// most MCP clients can't make use of raw image payloads.
}

// --------- encoder ---------

func registerEncoderTools(srv *mcp.Server, prefix string, e encoder.Encoder) {
	type positionIn struct {
		PositionType string `json:"position_type" jsonschema:"unspecified, ticks_count, or angle_degrees"`
	}
	type positionOut struct {
		Value        float64 `json:"value"`
		PositionType string  `json:"position_type"`
	}
	addTool(srv, prefix+"position", "Get the encoder's position",
		func(ctx context.Context, in positionIn) (positionOut, error) {
			pt := encoder.PositionTypeUnspecified
			switch in.PositionType {
			case "ticks_count":
				pt = encoder.PositionTypeTicks
			case "angle_degrees":
				pt = encoder.PositionTypeDegrees
			}
			v, ptOut, err := e.Position(ctx, pt, nil)
			return positionOut{Value: v, PositionType: ptOut.String()}, err
		})

	addVoid(srv, prefix+"reset_position", "Reset the encoder's position to zero",
		func(ctx context.Context, _ emptyIn) error {
			return e.ResetPosition(ctx, nil)
		})

	addTool(srv, prefix+"properties", "Get encoder properties",
		func(ctx context.Context, _ emptyIn) (encoder.Properties, error) {
			return e.Properties(ctx, nil)
		})
}

// --------- gantry ---------

func registerGantryTools(srv *mcp.Server, prefix string, g gantry.Gantry) {
	type positionsOut struct {
		PositionsMm []float64 `json:"positions_mm"`
	}
	addTool(srv, prefix+"position", "Get the gantry's current position per axis (mm)",
		func(ctx context.Context, _ emptyIn) (positionsOut, error) {
			p, err := g.Position(ctx, nil)
			return positionsOut{PositionsMm: p}, err
		})

	type moveIn struct {
		PositionsMm    []float64 `json:"positions_mm"`
		SpeedsMmPerSec []float64 `json:"speeds_mm_per_sec"`
	}
	addVoid(srv, prefix+"move_to_position", "Move the gantry to the given per-axis positions",
		func(ctx context.Context, in moveIn) error {
			return g.MoveToPosition(ctx, in.PositionsMm, in.SpeedsMmPerSec, nil)
		})

	type lengthsOut struct {
		LengthsMm []float64 `json:"lengths_mm"`
	}
	addTool(srv, prefix+"lengths", "Get the per-axis lengths of the gantry (mm)",
		func(ctx context.Context, _ emptyIn) (lengthsOut, error) {
			l, err := g.Lengths(ctx, nil)
			return lengthsOut{LengthsMm: l}, err
		})

	addTool(srv, prefix+"home", "Home the gantry",
		func(ctx context.Context, _ emptyIn) (struct {
			Homed bool `json:"homed"`
		}, error) {
			h, err := g.Home(ctx, nil)
			return struct {
				Homed bool `json:"homed"`
			}{Homed: h}, err
		})
}

// --------- gripper ---------

func registerGripperTools(srv *mcp.Server, prefix string, g gripper.Gripper) {
	addVoid(srv, prefix+"open", "Open the gripper",
		func(ctx context.Context, _ emptyIn) error {
			return g.Open(ctx, nil)
		})
	addTool(srv, prefix+"grab", "Close the gripper to grab; reports whether something was grabbed",
		func(ctx context.Context, _ emptyIn) (struct {
			Grabbed bool `json:"grabbed"`
		}, error) {
			ok, err := g.Grab(ctx, nil)
			return struct {
				Grabbed bool `json:"grabbed"`
			}{Grabbed: ok}, err
		})
	addTool(srv, prefix+"is_holding_something", "Report whether the gripper is currently holding something",
		func(ctx context.Context, _ emptyIn) (gripper.HoldingStatus, error) {
			return g.IsHoldingSomething(ctx, nil)
		})
}

// --------- input controller ---------

func registerInputTools(srv *mcp.Server, prefix string, c input.Controller) {
	type controlsOut struct {
		Controls []input.Control `json:"controls"`
	}
	addTool(srv, prefix+"controls", "List the controls (buttons/axes) on this input controller",
		func(ctx context.Context, _ emptyIn) (controlsOut, error) {
			cs, err := c.Controls(ctx, nil)
			return controlsOut{Controls: cs}, err
		})

	type eventInfo struct {
		Time    time.Time       `json:"time"`
		Event   input.EventType `json:"event"`
		Control input.Control   `json:"control"`
		Value   float64         `json:"value"`
	}
	type eventsOut struct {
		Events map[input.Control]eventInfo `json:"events"`
	}
	addTool(srv, prefix+"events", "Get the most recent event for each control",
		func(ctx context.Context, _ emptyIn) (eventsOut, error) {
			evs, err := c.Events(ctx, nil)
			out := map[input.Control]eventInfo{}
			for k, v := range evs {
				out[k] = eventInfo{Time: v.Time, Event: v.Event, Control: v.Control, Value: v.Value}
			}
			return eventsOut{Events: out}, err
		})
}

// --------- movement sensor ---------

func registerMovementSensorTools(srv *mcp.Server, prefix string, ms movementsensor.MovementSensor) {
	type positionOut struct {
		Latitude   float64 `json:"latitude"`
		Longitude  float64 `json:"longitude"`
		AltitudeM  float64 `json:"altitude_m"`
	}
	addTool(srv, prefix+"position", "Get GPS-style position (lat/long + altitude in meters)",
		func(ctx context.Context, _ emptyIn) (positionOut, error) {
			pt, alt, err := ms.Position(ctx, nil)
			out := positionOut{AltitudeM: alt}
			if pt != nil {
				out.Latitude = pt.Lat()
				out.Longitude = pt.Lng()
			}
			return out, err
		})

	addTool(srv, prefix+"linear_velocity", "Get linear velocity (m/s) as a 3D vector",
		func(ctx context.Context, _ emptyIn) (r3.Vector, error) {
			return ms.LinearVelocity(ctx, nil)
		})

	type angVelOut struct {
		X float64 `json:"x"`
		Y float64 `json:"y"`
		Z float64 `json:"z"`
	}
	addTool(srv, prefix+"angular_velocity", "Get angular velocity (deg/s) per axis",
		func(ctx context.Context, _ emptyIn) (angVelOut, error) {
			av, err := ms.AngularVelocity(ctx, nil)
			return angVelOut{X: av.X, Y: av.Y, Z: av.Z}, err
		})

	addTool(srv, prefix+"linear_acceleration", "Get linear acceleration (m/s^2) as a 3D vector",
		func(ctx context.Context, _ emptyIn) (r3.Vector, error) {
			return ms.LinearAcceleration(ctx, nil)
		})

	addTool(srv, prefix+"compass_heading", "Get compass heading in degrees [0,360)",
		func(ctx context.Context, _ emptyIn) (struct {
			HeadingDeg float64 `json:"heading_deg"`
		}, error) {
			h, err := ms.CompassHeading(ctx, nil)
			return struct {
				HeadingDeg float64 `json:"heading_deg"`
			}{HeadingDeg: h}, err
		})

	addTool(srv, prefix+"orientation", "Get orientation as an orientation vector (degrees)",
		func(ctx context.Context, _ emptyIn) (spatialmath.OrientationVectorDegrees, error) {
			o, err := ms.Orientation(ctx, nil)
			if err != nil || o == nil {
				return spatialmath.OrientationVectorDegrees{}, err
			}
			return *o.OrientationVectorDegrees(), nil
		})

	addTool(srv, prefix+"properties", "Report which movement-sensor capabilities are supported",
		func(ctx context.Context, _ emptyIn) (movementsensor.Properties, error) {
			p, err := ms.Properties(ctx, nil)
			if err != nil || p == nil {
				return movementsensor.Properties{}, err
			}
			return *p, nil
		})

	addTool(srv, prefix+"accuracy", "Get the sensor's accuracy estimate per measurement",
		func(ctx context.Context, _ emptyIn) (movementsensor.Accuracy, error) {
			a, err := ms.Accuracy(ctx, nil)
			if err != nil || a == nil {
				return movementsensor.Accuracy{}, err
			}
			return *a, nil
		})
}

// --------- pose tracker ---------

func registerPoseTrackerTools(srv *mcp.Server, prefix string, pt posetracker.PoseTracker) {
	type bodiesIn struct {
		BodyNames []string `json:"body_names"`
	}
	type frameOut struct {
		Frame string `json:"frame"`
		Pose  pose   `json:"pose"`
	}
	type posesOut struct {
		Poses map[string]frameOut `json:"poses"`
	}
	addTool(srv, prefix+"poses", "Get tracked poses for the named bodies",
		func(ctx context.Context, in bodiesIn) (posesOut, error) {
			ps, err := pt.Poses(ctx, in.BodyNames, nil)
			out := map[string]frameOut{}
			for name, pif := range ps {
				if pif == nil {
					continue
				}
				out[name] = frameOut{Frame: pif.Parent(), Pose: poseFromSpatial(pif.Pose())}
			}
			return posesOut{Poses: out}, err
		})
}

// --------- power sensor ---------

func registerPowerSensorTools(srv *mcp.Server, prefix string, ps powersensor.PowerSensor) {
	type voltageOut struct {
		Volts float64 `json:"volts"`
		IsAC  bool    `json:"is_ac"`
	}
	addTool(srv, prefix+"voltage", "Read voltage in volts; reports whether it is AC",
		func(ctx context.Context, _ emptyIn) (voltageOut, error) {
			v, ac, err := ps.Voltage(ctx, nil)
			return voltageOut{Volts: v, IsAC: ac}, err
		})

	type currentOut struct {
		Amps float64 `json:"amps"`
		IsAC bool    `json:"is_ac"`
	}
	addTool(srv, prefix+"current", "Read current in amps; reports whether it is AC",
		func(ctx context.Context, _ emptyIn) (currentOut, error) {
			a, ac, err := ps.Current(ctx, nil)
			return currentOut{Amps: a, IsAC: ac}, err
		})

	type powerOut struct {
		Watts float64 `json:"watts"`
	}
	addTool(srv, prefix+"power", "Read instantaneous power in watts",
		func(ctx context.Context, _ emptyIn) (powerOut, error) {
			w, err := ps.Power(ctx, nil)
			return powerOut{Watts: w}, err
		})
}

// --------- servo ---------

func registerServoTools(srv *mcp.Server, prefix string, s servo.Servo) {
	type moveIn struct {
		AngleDeg uint32 `json:"angle_deg"`
	}
	addVoid(srv, prefix+"move", "Move the servo to the given angle in degrees",
		func(ctx context.Context, in moveIn) error {
			return s.Move(ctx, in.AngleDeg, nil)
		})

	type posOut struct {
		AngleDeg uint32 `json:"angle_deg"`
	}
	addTool(srv, prefix+"position", "Get the servo's current angle in degrees",
		func(ctx context.Context, _ emptyIn) (posOut, error) {
			p, err := s.Position(ctx, nil)
			return posOut{AngleDeg: p}, err
		})
}

// --------- switch ---------

func registerSwitchTools(srv *mcp.Server, prefix string, sw viamswitch.Switch) {
	type setPosIn struct {
		Position uint32 `json:"position"`
	}
	addVoid(srv, prefix+"set_position", "Set the switch position by index",
		func(ctx context.Context, in setPosIn) error {
			return sw.SetPosition(ctx, in.Position, nil)
		})

	type getPosOut struct {
		Position uint32 `json:"position"`
	}
	addTool(srv, prefix+"get_position", "Get the switch's current position index",
		func(ctx context.Context, _ emptyIn) (getPosOut, error) {
			p, err := sw.GetPosition(ctx, nil)
			return getPosOut{Position: p}, err
		})

	type numPosOut struct {
		NumberOfPositions uint32   `json:"number_of_positions"`
		Labels            []string `json:"labels"`
	}
	addTool(srv, prefix+"get_number_of_positions", "Get the number of switch positions and their labels",
		func(ctx context.Context, _ emptyIn) (numPosOut, error) {
			n, labels, err := sw.GetNumberOfPositions(ctx, nil)
			return numPosOut{NumberOfPositions: n, Labels: labels}, err
		})
}

