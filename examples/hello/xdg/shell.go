// Copyright © 2008-2013 Kristian Høgsberg
// Copyright © 2013      Rafael Antognolli
// Copyright © 2013      Jasper St. Pierre
// Copyright © 2010-2013 Intel Corporation
// Copyright © 2015-2017 Samsung Electronics Co., Ltd
// Copyright © 2015-2017 Red Hat Inc.
//
// Permission is hereby granted, free of charge, to any person obtaining a
// copy of this software and associated documentation files (the "Software"),
// to deal in the Software without restriction, including without limitation
// the rights to use, copy, modify, merge, publish, distribute, sublicense,
// and/or sell copies of the Software, and to permit persons to whom the
// Software is furnished to do so, subject to the following conditions:
//
// The above copyright notice and this permission notice (including the next
// paragraph) shall be included in all copies or substantial portions of the
// Software.
//
// THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
// IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
// FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT.  IN NO EVENT SHALL
// THE AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
// LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING
// FROM, OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER
// DEALINGS IN THE SOFTWARE.

package xdg

import (
	"codeberg.org/tesselslate/wl"
	"codeberg.org/tesselslate/wl/wire"
)

// # Create desktop-style surfaces
//
// The [WmBase] interface is exposed as a global object enabling clients
// to turn their wl_surfaces into windows in a desktop environment. It
// defines the basic functionality needed for clients and the compositor to
// create windows that can be dragged, resized, maximized, etc, as well as
// creating transient windows such as popup menus.
type WmBase wire.Wrapper[wmBase]

type wmBase struct{}

func (wmBase) Interface() *wire.Interface {
	return &wmBaseIface
}

var wmBaseIface = wire.Interface{
	Name:       "xdg_wm_base",
	Dispatcher: &WmBaseListener{},
	ErrorStr:   func(v uint32) string { return WmBaseError(v).String() },
	NumFd:      []int{0},
}

// SetListener sets the listener for events received by the [WmBase].
func (S *WmBase) SetListener(l *WmBaseListener) {
	if l == nil {
		wire.Unwrap(*S).SetDispatcher(wmBaseIface.Dispatcher)
	} else {
		wire.Unwrap(*S).SetDispatcher(l)
	}
}

type WmBaseListener struct {
	// Unkeyed initialization is prohibited.
	_ struct{}

	// # Check if the client is alive
	//
	// The ping event asks the client if it's still alive. Pass the
	// serial specified in the event back to the compositor by sending
	// a "pong" request back with the specified serial. See [WmBase.Pong].
	//
	// Compositors can use this to determine if the client is still
	// alive. It's unspecified what will happen if the client doesn't
	// respond to the ping request, or in what timeframe. Clients should
	// try to respond in a reasonable amount of time. The “unresponsive”
	// error is provided for compositors that wish to disconnect unresponsive
	// clients.
	//
	// A compositor is free to ping in any way it wants, but a client must
	// always respond to any [WmBase] object it created.
	Ping func(self WmBase, serial uint32) error
}

func (S *WmBaseListener) Dispatch(O *wire.Object, M wire.Message, D bool) error {
	if err := M.BoundsCheck(wire.HeaderSize); err != nil {
		return err
	}
	switch M.ReadHeader().Op() {
	case 0:
		if err := M.BoundsCheck(4); err != nil {
			return err
		}
		serial := M.ReadUint()
		F := S.Ping
		if D {
			wire.DebugEvent(O, F == nil, "ping", serial)
		}
		if F != nil {
			return F(wire.Wrap[WmBase](O), serial)
		}
	default:
		return wire.ErrOpInvalid
	}
	return nil
}

// # Destroy WmBase
//
// Destroy this [WmBase] object.
//
// Destroying a bound [WmBase] object while there are surfaces
// still alive created by this [WmBase] object instance is illegal
// and will result in a defunct_surfaces error.
func (S *WmBase) Destroy() {
	O, C, M, D := wire.Prologue(*S)
	wire.Write(C, O, M, 0, nil)
	if D {
		wire.DebugRequest(O, "destroy")
	}
}

// # Create a positioner object
//
// Create a positioner object. A positioner object is used to position
// surfaces relative to some parent surface. See the interface description
// and [Surface.GetPopup] for details.
func (S *WmBase) CreatePositioner() Positioner {
	O, C, M, D := wire.Prologue(*S)
	var R Positioner
	R = wire.NewIdChild[Positioner](C, &M, O)
	wire.Write(C, O, M, 1, nil)
	if D {
		wire.DebugRequest(O, "create_positioner", (*wire.NewId)(wire.Unwrap(R)))
	}
	return R
}

// # Create a shell surface from a surface
//
// This creates an [Surface] for the given surface. An [Surface] is
// used as basis to define a role to a given surface, such as [Toplevel]
// or [Popup]. It also manages functionality shared between [Surface]
// based surface roles.
//
// While [Surface] itself is not a role, the corresponding surface may
// only be assigned a role extending [Surface], such as [Toplevel] or
// [Popup]. It is illegal to create an [Surface] for a wl_surface which
// already has anassigned role and this will result in a role error.
//
// See the documentation of [Surface] for more details about what an
// [Surface] is and how it is used.
func (S *WmBase) GetXdgSurface(surface wl.Surface) Surface {
	O, C, M, D := wire.Prologue(*S)
	var R Surface
	R = wire.NewIdChild[Surface](C, &M, O)
	M.WriteUint(wire.Unwrap(surface).Id())
	wire.Write(C, O, M, 2, nil)
	if D {
		wire.DebugRequest(O, "get_xdg_surface", (*wire.NewId)(wire.Unwrap(R)), wire.Unwrap(surface))
	}
	return R
}

// # Respond to a ping event
//
// A client must respond to a ping event with a pong request or
// the client may be deemed unresponsive. See [WmBaseListener.Ping]
// and xdg_wm_base.error.unresponsive.
func (S *WmBase) Pong(serial uint32) {
	O, C, M, D := wire.Prologue(*S)
	M.WriteUint(serial)
	wire.Write(C, O, M, 3, nil)
	if D {
		wire.DebugRequest(O, "pong", serial)
	}
}

type WmBaseError int32

const (
	WmBaseErrorRole                WmBaseError = 0
	WmBaseErrorDefunctSurfaces     WmBaseError = 1
	WmBaseErrorNotTheTopmostPopup  WmBaseError = 2
	WmBaseErrorInvalidPopupParent  WmBaseError = 3
	WmBaseErrorInvalidSurfaceState WmBaseError = 4
	WmBaseErrorInvalidPositioner   WmBaseError = 5
	WmBaseErrorUnresponsive        WmBaseError = 6
)

const strWmBaseError = "roledefunct_surfacesnot_the_topmost_popupinvalid_popup_parentinvalid_surface_stateinvalid_positionerunresponsive"

var idxWmBaseError = [...]uint32{0, 4, 20, 41, 61, 82, 100, 112}

func (v WmBaseError) String() string {
	return wire.FmtEnumIntArr("WmBaseError", strWmBaseError, idxWmBaseError[:], int32(v))
}

// # Child surface positioner
//
// The [Positioner] provides a collection of rules for the placement of a
// child surface relative to a parent surface. Rules can be defined to ensure
// the child surface remains within the visible area's borders, and to
// specify how the child surface changes its position, such as sliding along
// an axis, or flipping around a rectangle. These positioner-created rules are
// constrained by the requirement that a child surface must intersect with or
// be at least partially adjacent to its parent surface.
//
// See the various requests for details about possible rules.
//
// At the time of the request, the compositor makes a copy of the rules
// specified by the [Positioner]. Thus, after the request is complete the
// [Positioner] object can be destroyed or reused; further changes to the
// object will have no effect on previous usages.
//
// For an [Positioner] object to be considered complete, it must have a
// non-zero size set by set_size, and a non-zero anchor rectangle set by
// set_anchor_rect. Passing an incomplete [Positioner] object when
// positioning a surface raises an invalid_positioner error.
type Positioner wire.Wrapper[positioner]

type positioner struct{}

func (positioner) Interface() *wire.Interface {
	return &positionerIface
}

var positionerIface = wire.Interface{
	Name:       "xdg_positioner",
	Dispatcher: nil,
	ErrorStr:   func(v uint32) string { return PositionerError(v).String() },
	NumFd:      nil,
}

// # Destroy the Positioner object
//
// Notify the compositor that the [Positioner] will no longer be used.
func (S *Positioner) Destroy() {
	O, C, M, D := wire.Prologue(*S)
	wire.Write(C, O, M, 0, nil)
	if D {
		wire.DebugRequest(O, "destroy")
	}
}

// # Set the size of the to-be positioned rectangle
//
// Set the size of the surface that is to be positioned with the positioner
// object. The size is in surface-local coordinates and corresponds to the
// window geometry. See [Surface.SetWindowGeometry].
//
// If a zero or negative size is set the invalid_input error is raised.
func (S *Positioner) SetSize(width int32, height int32) {
	O, C, M, D := wire.Prologue(*S)
	M.WriteInt(width)
	M.WriteInt(height)
	wire.Write(C, O, M, 1, nil)
	if D {
		wire.DebugRequest(O, "set_size", width, height)
	}
}

// # Set the anchor rectangle within the parent surface
//
// Specify the anchor rectangle within the parent surface that the child
// surface will be placed relative to. The rectangle is relative to the
// window geometry as defined by [Surface.SetWindowGeometry] of the
// parent surface.
//
// When the [Positioner] object is used to position a child surface, the
// anchor rectangle may not extend outside the window geometry of the
// positioned child's parent surface.
//
// If a negative size is set the invalid_input error is raised.
func (S *Positioner) SetAnchorRect(x int32, y int32, width int32, height int32) {
	O, C, M, D := wire.Prologue(*S)
	M.WriteInt(x)
	M.WriteInt(y)
	M.WriteInt(width)
	M.WriteInt(height)
	wire.Write(C, O, M, 2, nil)
	if D {
		wire.DebugRequest(O, "set_anchor_rect", x, y, width, height)
	}
}

// # Set anchor rectangle anchor
//
// Defines the anchor point for the anchor rectangle. The specified anchor
// is used to derive an anchor point that the child surface will be
// positioned relative to. If a corner anchor is set (e.g. 'top_left' or
// 'bottom_right'), the anchor point will be at the specified corner;
// otherwise, the derived anchor point will be centered on the specified
// edge, or in the center of the anchor rectangle if no edge is specified.
func (S *Positioner) SetAnchor(anchor PositionerAnchor) {
	O, C, M, D := wire.Prologue(*S)
	M.WriteUint(uint32(anchor))
	wire.Write(C, O, M, 3, nil)
	if D {
		wire.DebugRequest(O, "set_anchor", uint32(anchor))
	}
}

// # Set child surface gravity
//
// Defines in what direction a surface should be positioned, relative to
// the anchor point of the parent surface. If a corner gravity is
// specified (e.g. 'bottom_right' or 'top_left'), then the child surface
// will be placed towards the specified gravity; otherwise, the child
// surface will be centered over the anchor point on any axis that had no
// gravity specified. If the gravity is not in the ‘gravity’ enum, an
// invalid_input error is raised.
func (S *Positioner) SetGravity(gravity PositionerGravity) {
	O, C, M, D := wire.Prologue(*S)
	M.WriteUint(uint32(gravity))
	wire.Write(C, O, M, 4, nil)
	if D {
		wire.DebugRequest(O, "set_gravity", uint32(gravity))
	}
}

// # Set the adjustment to be done when constrained
//
// Specify how the window should be positioned if the originally intended
// position caused the surface to be constrained, meaning at least
// partially outside positioning boundaries set by the compositor. The
// adjustment is set by constructing a bitmask describing the adjustment to
// be made when the surface is constrained on that axis.
//
// If no bit for one axis is set, the compositor will assume that the child
// surface should not change its position on that axis when constrained.
//
// If more than one bit for one axis is set, the order of how adjustments
// are applied is specified in the corresponding adjustment descriptions.
//
// The default adjustment is none.
func (S *Positioner) SetConstraintAdjustment(constraintAdjustment PositionerConstraintAdjustment) {
	O, C, M, D := wire.Prologue(*S)
	M.WriteUint(uint32(constraintAdjustment))
	wire.Write(C, O, M, 5, nil)
	if D {
		wire.DebugRequest(O, "set_constraint_adjustment", uint32(constraintAdjustment))
	}
}

// # Set surface position offset
//
// Specify the surface position offset relative to the position of the
// anchor on the anchor rectangle and the anchor on the surface. For
// example if the anchor of the anchor rectangle is at (x, y), the surface
// has the gravity bottom|right, and the offset is (ox, oy), the calculated
// surface position will be (x + ox, y + oy). The offset position of the
// surface is the one used for constraint testing. See
// set_constraint_adjustment.
//
// An example use case is placing a popup menu on top of a user interface
// element, while aligning the user interface element of the parent surface
// with some user interface element placed somewhere in the popup surface.
func (S *Positioner) SetOffset(x int32, y int32) {
	O, C, M, D := wire.Prologue(*S)
	M.WriteInt(x)
	M.WriteInt(y)
	wire.Write(C, O, M, 6, nil)
	if D {
		wire.DebugRequest(O, "set_offset", x, y)
	}
}

// # Continuously reconstrain the surface
//
// When set reactive, the surface is reconstrained if the conditions used
// for constraining changed, e.g. the parent window moved.
//
// If the conditions changed and the popup was reconstrained, an
// [PopupListener.Configure] event is sent with updated geometry, followed by an
// [SurfaceListener.Configure] event.
func (S *Positioner) SetReactive() {
	O, C, M, D := wire.Prologue(*S)
	wire.Write(C, O, M, 7, nil)
	if D {
		wire.DebugRequest(O, "set_reactive")
	}
}

// # Set parent size
//
// Set the parent window geometry the compositor should use when
// positioning the popup. The compositor may use this information to
// determine the future state the popup should be constrained using. If
// this doesn't match the dimension of the parent the popup is eventually
// positioned against, the behavior is undefined.
//
// The arguments are given in the surface-local coordinate space.
func (S *Positioner) SetParentSize(parentWidth int32, parentHeight int32) {
	O, C, M, D := wire.Prologue(*S)
	M.WriteInt(parentWidth)
	M.WriteInt(parentHeight)
	wire.Write(C, O, M, 8, nil)
	if D {
		wire.DebugRequest(O, "set_parent_size", parentWidth, parentHeight)
	}
}

// # Set parent configure this is a response to
//
// Set the serial of an [SurfaceListener.Configure] event this positioner will be
// used in response to. The compositor may use this information together
// with set_parent_size to determine what future state the popup should be
// constrained using.
func (S *Positioner) SetParentConfigure(serial uint32) {
	O, C, M, D := wire.Prologue(*S)
	M.WriteUint(serial)
	wire.Write(C, O, M, 9, nil)
	if D {
		wire.DebugRequest(O, "set_parent_configure", serial)
	}
}

type PositionerError int32

const (
	PositionerErrorInvalidInput PositionerError = 0
)

const strPositionerError = "invalid_input"

var idxPositionerError = [...]uint32{0, 13}

func (v PositionerError) String() string {
	return wire.FmtEnumIntArr("PositionerError", strPositionerError, idxPositionerError[:], int32(v))
}

type PositionerAnchor int32

const (
	PositionerAnchorNone        PositionerAnchor = 0
	PositionerAnchorTop         PositionerAnchor = 1
	PositionerAnchorBottom      PositionerAnchor = 2
	PositionerAnchorLeft        PositionerAnchor = 3
	PositionerAnchorRight       PositionerAnchor = 4
	PositionerAnchorTopLeft     PositionerAnchor = 5
	PositionerAnchorBottomLeft  PositionerAnchor = 6
	PositionerAnchorTopRight    PositionerAnchor = 7
	PositionerAnchorBottomRight PositionerAnchor = 8
)

const strPositionerAnchor = "nonetopbottomleftrighttop_leftbottom_lefttop_rightbottom_right"

var idxPositionerAnchor = [...]uint32{0, 4, 7, 13, 17, 22, 30, 41, 50, 62}

func (v PositionerAnchor) String() string {
	return wire.FmtEnumIntArr("PositionerAnchor", strPositionerAnchor, idxPositionerAnchor[:], int32(v))
}

type PositionerGravity int32

const (
	PositionerGravityNone        PositionerGravity = 0
	PositionerGravityTop         PositionerGravity = 1
	PositionerGravityBottom      PositionerGravity = 2
	PositionerGravityLeft        PositionerGravity = 3
	PositionerGravityRight       PositionerGravity = 4
	PositionerGravityTopLeft     PositionerGravity = 5
	PositionerGravityBottomLeft  PositionerGravity = 6
	PositionerGravityTopRight    PositionerGravity = 7
	PositionerGravityBottomRight PositionerGravity = 8
)

const strPositionerGravity = "nonetopbottomleftrighttop_leftbottom_lefttop_rightbottom_right"

var idxPositionerGravity = [...]uint32{0, 4, 7, 13, 17, 22, 30, 41, 50, 62}

func (v PositionerGravity) String() string {
	return wire.FmtEnumIntArr("PositionerGravity", strPositionerGravity, idxPositionerGravity[:], int32(v))
}

// # Constraint adjustments
//
// The constraint adjustment value define ways the compositor will adjust
// the position of the surface, if the unadjusted position would result
// in the surface being partly constrained.
//
// Whether a surface is considered 'constrained' is left to the compositor
// to determine. For example, the surface may be partly outside the
// compositor's defined 'work area', thus necessitating the child surface's
// position be adjusted until it is entirely inside the work area.
//
// The adjustments can be combined, according to a defined precedence: 1)
// Flip, 2) Slide, 3) Resize.
type PositionerConstraintAdjustment uint32

const (

	// # Don't move the child surface when constrained
	//
	// Don't alter the surface position even if it is constrained on some
	// axis, for example partially outside the edge of an output.
	PositionerConstraintAdjustmentNone PositionerConstraintAdjustment = 0

	// # Move along the x axis until unconstrained
	//
	// Slide the surface along the x axis until it is no longer constrained.
	//
	// First try to slide towards the direction of the gravity on the x axis
	// until either the edge in the opposite direction of the gravity is
	// unconstrained or the edge in the direction of the gravity is
	// constrained.
	//
	// Then try to slide towards the opposite direction of the gravity on the
	// x axis until either the edge in the direction of the gravity is
	// unconstrained or the edge in the opposite direction of the gravity is
	// constrained.
	PositionerConstraintAdjustmentSlideX PositionerConstraintAdjustment = 1

	// # Move along the y axis until unconstrained
	//
	// Slide the surface along the y axis until it is no longer constrained.
	//
	// First try to slide towards the direction of the gravity on the y axis
	// until either the edge in the opposite direction of the gravity is
	// unconstrained or the edge in the direction of the gravity is
	// constrained.
	//
	// Then try to slide towards the opposite direction of the gravity on the
	// y axis until either the edge in the direction of the gravity is
	// unconstrained or the edge in the opposite direction of the gravity is
	// constrained.
	PositionerConstraintAdjustmentSlideY PositionerConstraintAdjustment = 2

	// # Invert the anchor and gravity on the x axis
	//
	// Invert the anchor and gravity on the x axis if the surface is
	// constrained on the x axis. For example, if the left edge of the
	// surface is constrained, the gravity is 'left' and the anchor is
	// 'left', change the gravity to 'right' and the anchor to 'right'.
	//
	// If the adjusted position also ends up being constrained, the resulting
	// position of the flip_x adjustment will be the one before the
	// adjustment.
	PositionerConstraintAdjustmentFlipX PositionerConstraintAdjustment = 4

	// # Invert the anchor and gravity on the y axis
	//
	// Invert the anchor and gravity on the y axis if the surface is
	// constrained on the y axis. For example, if the bottom edge of the
	// surface is constrained, the gravity is 'bottom' and the anchor is
	// 'bottom', change the gravity to 'top' and the anchor to 'top'.
	//
	// The adjusted position is calculated given the original anchor
	// rectangle and offset, but with the new flipped anchor and gravity
	// values.
	//
	// If the adjusted position also ends up being constrained, the resulting
	// position of the flip_y adjustment will be the one before the
	// adjustment.
	PositionerConstraintAdjustmentFlipY PositionerConstraintAdjustment = 8

	// # Horizontally resize the surface
	//
	// Resize the surface horizontally so that it is completely
	// unconstrained.
	PositionerConstraintAdjustmentResizeX PositionerConstraintAdjustment = 16

	// # Vertically resize the surface
	//
	// Resize the surface vertically so that it is completely unconstrained.
	PositionerConstraintAdjustmentResizeY PositionerConstraintAdjustment = 32
)

func (v PositionerConstraintAdjustment) String() string {
	return wire.FmtEnumUint("PositionerConstraintAdjustment", uint32(v))
}

// # Desktop user interface surface base interface
//
//	An interface that may be implemented by a wl_surface, for
//	implementations that provide a desktop-style user interface.
//
//	It provides a base set of functionality required to construct user
//	interface elements requiring management by the compositor, such as
//	toplevel windows, menus, etc. The types of functionality are split into
//	[Surface] roles.
//
//	Creating an [Surface] does not set the role for a wl_surface. In order
//	to map an [Surface], the client must create a role-specific object
//	using, e.g., get_toplevel, get_popup. The wl_surface for any given
//	[Surface] can have at most one role, and may not be assigned any role
//	not based on [Surface].
//
//	A role must be assigned before any other requests are made to the
//	[Surface] object.
//
//	The client must call wl_surface.commit on the corresponding wl_surface
//	for the [Surface] state to take effect.
//
//	Creating an [Surface] from a wl_surface which has a buffer attached or
//	committed is a client error, and any attempts by a client to attach or
//	manipulate a buffer prior to the first [SurfaceListener.Configure] call must
//	also be treated as errors.
//
//	After creating a role-specific object and setting it up (e.g. by sending
//	the title, app ID, size constraints, parent, etc), the client must
//	perform an initial commit without any buffer attached. The compositor
//	will reply with initial wl_surface state such as
//	wl_surface.preferred_buffer_scale followed by an [SurfaceListener.Configure]
//	event. The client must acknowledge it and is then allowed to attach a
//	buffer to map the surface.
//
//	Mapping an xdg_surface-based role surface is defined as making it
//	possible for the surface to be shown by the compositor. Note that
//	a mapped surface is not guaranteed to be visible once it is mapped.
//
//	For an [Surface] to be mapped by the compositor, the following
//	conditions must be met:
//	(1) the client has assigned an xdg_surface-based role to the surface
//	(2) the client has set and committed the [Surface] state and the
//
// role-dependent state to the surface
//
//	(3) the client has committed a buffer to the surface
//
//	A newly-unmapped surface is considered to have met condition (1) out
//	of the 3 required conditions for mapping a surface if its role surface
//	has not been destroyed, i.e. the client must perform the initial commit
//	again before attaching a buffer.
type Surface wire.Wrapper[surface]

type surface struct{}

func (surface) Interface() *wire.Interface {
	return &surfaceIface
}

var surfaceIface = wire.Interface{
	Name:       "xdg_surface",
	Dispatcher: &SurfaceListener{},
	ErrorStr:   func(v uint32) string { return SurfaceError(v).String() },
	NumFd:      []int{0},
}

// SetListener sets the listener for events received by the [Surface].
func (S *Surface) SetListener(l *SurfaceListener) {
	if l == nil {
		wire.Unwrap(*S).SetDispatcher(surfaceIface.Dispatcher)
	} else {
		wire.Unwrap(*S).SetDispatcher(l)
	}
}

type SurfaceListener struct {
	// Unkeyed initialization is prohibited.
	_ struct{}

	// # Suggest a surface change
	//
	// The configure event marks the end of a configure sequence. A configure
	// sequence is a set of one or more events configuring the state of the
	// [Surface], including the final [SurfaceListener.Configure] event.
	//
	// Where applicable, [Surface] surface roles will during a configure
	// sequence extend this event as a latched state sent as events before the
	// [SurfaceListener.Configure] event. Such events should be considered to make up
	// a set of atomically applied configuration states, where the
	// [SurfaceListener.Configure] commits the accumulated state.
	//
	// Clients should arrange their surface for the new states, and then send
	// an ack_configure request with the serial sent in this configure event at
	// some point before committing the new surface.
	//
	// If the client receives multiple configure events before it can respond
	// to one, it is free to discard all but the last event it received.
	Configure func(self Surface, serial uint32) error
}

func (S *SurfaceListener) Dispatch(O *wire.Object, M wire.Message, D bool) error {
	if err := M.BoundsCheck(wire.HeaderSize); err != nil {
		return err
	}
	switch M.ReadHeader().Op() {
	case 0:
		if err := M.BoundsCheck(4); err != nil {
			return err
		}
		serial := M.ReadUint()
		F := S.Configure
		if D {
			wire.DebugEvent(O, F == nil, "configure", serial)
		}
		if F != nil {
			return F(wire.Wrap[Surface](O), serial)
		}
	default:
		return wire.ErrOpInvalid
	}
	return nil
}

// # Destroy the Surface
//
// Destroy the [Surface] object. An [Surface] must only be destroyed
// after its role object has been destroyed, otherwise
// a defunct_role_object error is raised.
func (S *Surface) Destroy() {
	O, C, M, D := wire.Prologue(*S)
	wire.Write(C, O, M, 0, nil)
	if D {
		wire.DebugRequest(O, "destroy")
	}
}

// # Assign the Toplevel surface role
//
// This creates an [Toplevel] object for the given [Surface] and gives
// the associated wl_surface the [Toplevel] role.
//
// See the documentation of [Toplevel] for more details about what an
// [Toplevel] is and how it is used.
func (S *Surface) GetToplevel() Toplevel {
	O, C, M, D := wire.Prologue(*S)
	var R Toplevel
	R = wire.NewIdChild[Toplevel](C, &M, O)
	wire.Write(C, O, M, 1, nil)
	if D {
		wire.DebugRequest(O, "get_toplevel", (*wire.NewId)(wire.Unwrap(R)))
	}
	return R
}

// # Assign the Popup surface role
//
// This creates an [Popup] object for the given [Surface] and gives
// the associated wl_surface the [Popup] role.
//
// If null is passed as a parent, a parent surface must be specified using
// some other protocol, before committing the initial state.
//
// See the documentation of [Popup] for more details about what an
// [Popup] is and how it is used.
func (S *Surface) GetPopup(parent Surface, positioner Positioner) Popup {
	O, C, M, D := wire.Prologue(*S)
	var R Popup
	R = wire.NewIdChild[Popup](C, &M, O)
	M.WriteUint(wire.Unwrap(parent).Id())
	M.WriteUint(wire.Unwrap(positioner).Id())
	wire.Write(C, O, M, 2, nil)
	if D {
		wire.DebugRequest(O, "get_popup", (*wire.NewId)(wire.Unwrap(R)), wire.Unwrap(parent), wire.Unwrap(positioner))
	}
	return R
}

// # Set the new window geometry
//
// The window geometry of a surface is its "visible bounds" from the
// user's perspective. Client-side decorations often have invisible
// portions like drop-shadows which should be ignored for the
// purposes of aligning, placing and constraining windows. Note that
// in some situations, compositors may clip rendering to the window
// geometry, so the client should avoid putting functional elements
// outside of it.
//
// The window geometry is double-buffered state, see wl_surface.commit.
//
// When maintaining a position, the compositor should treat the (x, y)
// coordinate of the window geometry as the top left corner of the window.
// A client changing the (x, y) window geometry coordinate should in
// general not alter the position of the window.
//
// Once the window geometry of the surface is set, it is not possible to
// unset it, and it will remain the same until set_window_geometry is
// called again, even if a new subsurface or buffer is attached.
//
// If never set, the value is the full bounds of the surface,
// including any subsurfaces. This updates dynamically on every
// commit. This unset is meant for extremely simple clients.
//
// The arguments are given in the surface-local coordinate space of
// the wl_surface associated with this [Surface], and may extend outside
// of the wl_surface itself to mark parts of the subsurface tree as part of
// the window geometry.
//
// When applied, the effective window geometry will be the set window
// geometry clamped to the bounding rectangle of the combined
// geometry of the surface of the [Surface] and the associated
// subsurfaces.
//
// The effective geometry will not be recalculated unless a new call to
// set_window_geometry is done and the new pending surface state is
// subsequently applied.
//
// The width and height of the effective window geometry must be
// greater than zero. Setting an invalid size will raise an
// invalid_size error.
func (S *Surface) SetWindowGeometry(x int32, y int32, width int32, height int32) {
	O, C, M, D := wire.Prologue(*S)
	M.WriteInt(x)
	M.WriteInt(y)
	M.WriteInt(width)
	M.WriteInt(height)
	wire.Write(C, O, M, 3, nil)
	if D {
		wire.DebugRequest(O, "set_window_geometry", x, y, width, height)
	}
}

// # Ack a configure event
//
// When a configure event is received, if a client commits the
// surface in response to the configure event, then the client
// must make an ack_configure request sometime before the commit
// request, passing along the serial of the configure event.
//
// For instance, for toplevel surfaces the compositor might use this
// information to move a surface to the top left only when the client has
// drawn itself for the maximized or fullscreen state.
//
// If the client receives multiple configure events before it
// can respond to one, it only has to ack the last configure event.
// Acking a configure event that was never sent raises an invalid_serial
// error.
//
// A client is not required to commit immediately after sending
// an ack_configure request - it may even ack_configure several times
// before its next surface commit.
//
// A client may send multiple ack_configure requests before committing, but
// only the last request sent before a commit indicates which configure
// event the client really is responding to.
//
// Sending an ack_configure request consumes the serial number sent with
// the request, as well as serial numbers sent by all configure events
// sent on this [Surface] prior to the configure event referenced by
// the committed serial.
//
// It is an error to issue multiple ack_configure requests referencing a
// serial from the same configure event, or to issue an ack_configure
// request referencing a serial from a configure event issued before the
// event identified by the last ack_configure request for the same
// [Surface]. Doing so will raise an invalid_serial error.
func (S *Surface) AckConfigure(serial uint32) {
	O, C, M, D := wire.Prologue(*S)
	M.WriteUint(serial)
	wire.Write(C, O, M, 4, nil)
	if D {
		wire.DebugRequest(O, "ack_configure", serial)
	}
}

type SurfaceError int32

const (
	SurfaceErrorNotConstructed     SurfaceError = 1
	SurfaceErrorAlreadyConstructed SurfaceError = 2
	SurfaceErrorUnconfiguredBuffer SurfaceError = 3
	SurfaceErrorInvalidSerial      SurfaceError = 4
	SurfaceErrorInvalidSize        SurfaceError = 5
	SurfaceErrorDefunctRoleObject  SurfaceError = 6
)

const strSurfaceError = "not_constructedalready_constructedunconfigured_bufferinvalid_serialinvalid_sizedefunct_role_object"

var mapSurfaceError = map[int32]string{1: strSurfaceError[0:15], 2: strSurfaceError[15:34], 3: strSurfaceError[34:53], 4: strSurfaceError[53:67], 5: strSurfaceError[67:79], 6: strSurfaceError[79:98]}

func (v SurfaceError) String() string {
	return wire.FmtEnumIntMap("SurfaceError", mapSurfaceError, int32(v))
}

// # Toplevel surface
//
// This interface defines an [Surface] role which allows a surface to,
// among other things, set window-like properties such as maximize,
// fullscreen, and minimize, set application-specific metadata like title and
// id, and well as trigger user interactive operations such as interactive
// resize and move.
//
// An [Toplevel] by default is responsible for providing the full intended
// visual representation of the toplevel, which depending on the window
// state, may mean things like a title bar, window controls and drop shadow.
//
// Unmapping an [Toplevel] means that the surface cannot be shown
// by the compositor until it is explicitly mapped again.
// All active operations (e.g., move, resize) are canceled and all
// attributes (e.g. title, state, stacking, ...) are discarded for
// an [Toplevel] surface when it is unmapped. The [Toplevel] returns to
// the state it had right after [Surface.GetToplevel]. The client
// can re-map the toplevel by performing a commit without any buffer
// attached, waiting for a configure event and handling it as usual (see
// [Surface] description).
//
// Attaching a null buffer to a toplevel unmaps the surface.
type Toplevel wire.Wrapper[toplevel]

type toplevel struct{}

func (toplevel) Interface() *wire.Interface {
	return &toplevelIface
}

var toplevelIface = wire.Interface{
	Name:       "xdg_toplevel",
	Dispatcher: &ToplevelListener{},
	ErrorStr:   func(v uint32) string { return ToplevelError(v).String() },
	NumFd:      []int{0, 0, 0, 0},
}

// SetListener sets the listener for events received by the [Toplevel].
func (S *Toplevel) SetListener(l *ToplevelListener) {
	if l == nil {
		wire.Unwrap(*S).SetDispatcher(toplevelIface.Dispatcher)
	} else {
		wire.Unwrap(*S).SetDispatcher(l)
	}
}

type ToplevelListener struct {
	// Unkeyed initialization is prohibited.
	_ struct{}

	// # Suggest a surface change
	//
	// This configure event asks the client to resize its toplevel surface or
	// to change its state. The configured state should not be applied
	// immediately. See [SurfaceListener.Configure] for details.
	//
	// The width and height arguments specify a hint to the window
	// about how its surface should be resized in window geometry
	// coordinates. See set_window_geometry.
	//
	// If the width or height arguments are zero, it means the client
	// should decide its own window dimension. This may happen when the
	// compositor needs to configure the state of the surface but doesn't
	// have any information about any previous or expected dimension.
	//
	// The states listed in the event specify how the width/height
	// arguments should be interpreted, and possibly how it should be
	// drawn.
	//
	// The states are sent as an array of 32-bit unsigned integers in
	// native endianness. State values are defined in the state enum.
	//
	// Clients must send an ack_configure in response to this event. See
	// [SurfaceListener.Configure] and [Surface.AckConfigure] for details.
	Configure func(self Toplevel, width int32, height int32, states []byte) error

	// # Surface wants to be closed
	//
	// The close event is sent by the compositor when the user
	// wants the surface to be closed. This should be equivalent to
	// the user clicking the close button in client-side decorations,
	// if your application has any.
	//
	// This is only a request that the user intends to close the
	// window. The client may choose to ignore this request, or show
	// a dialog to ask the user to save their data, etc.
	Close func(self Toplevel) error

	// # Recommended window geometry bounds
	//
	// The configure_bounds event may be sent prior to a [ToplevelListener.Configure]
	// event to communicate the bounds a window geometry size is recommended
	// to constrain to.
	//
	// The passed width and height are in surface coordinate space. If width
	// and height are 0, it means bounds is unknown and equivalent to as if no
	// configure_bounds event was ever sent for this surface.
	//
	// The bounds can for example correspond to the size of a monitor excluding
	// any panels or other shell components, so that a surface isn't created in
	// a way that it cannot fit.
	//
	// The bounds may change at any point, and in such a case, a new
	// [ToplevelListener.ConfigureBounds] will be sent, followed by
	// [ToplevelListener.Configure] and [SurfaceListener.Configure].
	ConfigureBounds func(self Toplevel, width int32, height int32) error

	// # Compositor capabilities
	//
	// This event advertises the capabilities supported by the compositor. If
	// a capability isn't supported, clients should hide or disable the UI
	// elements that expose this functionality. For instance, if the
	// compositor doesn't advertise support for minimized toplevels, a button
	// triggering the set_minimized request should not be displayed.
	//
	// The compositor will ignore requests it doesn't support. For instance,
	// a compositor which doesn't advertise support for minimized will ignore
	// set_minimized requests.
	//
	// Compositors must send this event once before the first
	// [SurfaceListener.Configure] event. When the capabilities change, compositors
	// must send this event again and then send an [SurfaceListener.Configure]
	// event.
	//
	// The configured state should not be applied immediately. See
	// [SurfaceListener.Configure] for details.
	//
	// The capabilities are sent as an array of 32-bit unsigned integers in
	// native endianness. Capability values are defined in the wm_capabilities enum.
	WmCapabilities func(self Toplevel, capabilities []byte) error
}

func (S *ToplevelListener) Dispatch(O *wire.Object, M wire.Message, D bool) error {
	if err := M.BoundsCheck(wire.HeaderSize); err != nil {
		return err
	}
	switch M.ReadHeader().Op() {
	case 0:
		if err := M.BoundsCheck(12); err != nil {
			return err
		}
		width := M.ReadInt()
		height := M.ReadInt()
		states, err := M.ReadArray()
		if err != nil {
			return err
		}
		F := S.Configure
		if D {
			wire.DebugEvent(O, F == nil, "configure", width, height, states)
		}
		if F != nil {
			return F(wire.Wrap[Toplevel](O), width, height, states)
		}
	case 1:
		F := S.Close
		if D {
			wire.DebugEvent(O, F == nil, "close")
		}
		if F != nil {
			return F(wire.Wrap[Toplevel](O))
		}
	case 2:
		if err := M.BoundsCheck(8); err != nil {
			return err
		}
		width := M.ReadInt()
		height := M.ReadInt()
		F := S.ConfigureBounds
		if D {
			wire.DebugEvent(O, F == nil, "configure_bounds", width, height)
		}
		if F != nil {
			return F(wire.Wrap[Toplevel](O), width, height)
		}
	case 3:
		if err := M.BoundsCheck(4); err != nil {
			return err
		}
		capabilities, err := M.ReadArray()
		if err != nil {
			return err
		}
		F := S.WmCapabilities
		if D {
			wire.DebugEvent(O, F == nil, "wm_capabilities", capabilities)
		}
		if F != nil {
			return F(wire.Wrap[Toplevel](O), capabilities)
		}
	default:
		return wire.ErrOpInvalid
	}
	return nil
}

// # Destroy the Toplevel
//
// This request destroys the role surface and unmaps the surface;
// see "Unmapping" behavior in interface section for details.
func (S *Toplevel) Destroy() {
	O, C, M, D := wire.Prologue(*S)
	wire.Write(C, O, M, 0, nil)
	if D {
		wire.DebugRequest(O, "destroy")
	}
}

// # Set the parent of this surface
//
// Set the "parent" of this surface. This surface should be stacked
// above the parent surface and all other ancestor surfaces.
//
// Parent surfaces should be set on dialogs, toolboxes, or other
// "auxiliary" surfaces, so that the parent is raised when the dialog
// is raised.
//
// Setting a null parent for a child surface unsets its parent. Setting
// a null parent for a surface which currently has no parent is a no-op.
//
// Only mapped surfaces can have child surfaces. Setting a parent which
// is not mapped is equivalent to setting a null parent. If a surface
// becomes unmapped, its children's parent is set to the parent of
// the now-unmapped surface. If the now-unmapped surface has no parent,
// its children's parent is unset. If the now-unmapped surface becomes
// mapped again, its parent-child relationship is not restored.
//
// The parent toplevel must not be one of the child toplevel's
// descendants, and the parent must be different from the child toplevel,
// otherwise the invalid_parent protocol error is raised.
func (S *Toplevel) SetParent(parent Toplevel) {
	O, C, M, D := wire.Prologue(*S)
	M.WriteUint(wire.Unwrap(parent).Id())
	wire.Write(C, O, M, 1, nil)
	if D {
		wire.DebugRequest(O, "set_parent", wire.Unwrap(parent))
	}
}

// # Set surface title
//
// Set a short title for the surface.
//
// This string may be used to identify the surface in a task bar,
// window list, or other user interface elements provided by the
// compositor.
//
// The string must be encoded in UTF-8.
func (S *Toplevel) SetTitle(title *string) {
	O, C, M, D := wire.Prologue(*S)
	M.WriteString(title)
	wire.Write(C, O, M, 2, nil)
	if D {
		wire.DebugRequest(O, "set_title", title)
	}
}

// # Set application ID
//
// Set an application identifier for the surface.
//
// The app ID identifies the general class of applications to which
// the surface belongs. The compositor can use this to group multiple
// surfaces together, or to determine how to launch a new application.
//
// For D-Bus activatable applications, the app ID is used as the D-Bus
// service name.
//
// The compositor shell will try to group application surfaces together
// by their app ID. As a best practice, it is suggested to select app
// ID's that match the basename of the application's .desktop file.
// For example, "org.freedesktop.FooViewer" where the .desktop file is
// "org.freedesktop.FooViewer.desktop".
//
// Like other properties, a set_app_id request can be sent after the
// [Toplevel] has been mapped to update the property.
//
// See the desktop-entry specification [0] for more details on
// application identifiers and how they relate to well-known D-Bus
// names and .desktop files.
//
// [0] https://standards.freedesktop.org/desktop-entry-spec/
func (S *Toplevel) SetAppId(appId *string) {
	O, C, M, D := wire.Prologue(*S)
	M.WriteString(appId)
	wire.Write(C, O, M, 3, nil)
	if D {
		wire.DebugRequest(O, "set_app_id", appId)
	}
}

// # Show the window menu
//
// Clients implementing client-side decorations might want to show
// a context menu when right-clicking on the decorations, giving the
// user a menu that they can use to maximize or minimize the window.
//
// This request asks the compositor to pop up such a window menu at
// the given position, relative to the local surface coordinates of
// the parent surface. There are no guarantees as to what menu items
// the window menu contains, or even if a window menu will be drawn
// at all.
//
// This request must be used in response to some sort of user action
// like a button press, key press, or touch down event.
func (S *Toplevel) ShowWindowMenu(seat wl.Seat, serial uint32, x int32, y int32) {
	O, C, M, D := wire.Prologue(*S)
	M.WriteUint(wire.Unwrap(seat).Id())
	M.WriteUint(serial)
	M.WriteInt(x)
	M.WriteInt(y)
	wire.Write(C, O, M, 4, nil)
	if D {
		wire.DebugRequest(O, "show_window_menu", wire.Unwrap(seat), serial, x, y)
	}
}

// # Start an interactive move
//
// Start an interactive, user-driven move of the surface.
//
// This request must be used in response to some sort of user action
// like a button press, key press, or touch down event. The passed
// serial is used to determine the type of interactive move (touch,
// pointer, etc).
//
// The server may ignore move requests depending on the state of
// the surface (e.g. fullscreen or maximized), or if the passed serial
// is no longer valid.
//
// If triggered, the surface will lose the focus of the device
// (wl_pointer, wl_touch, etc) used for the move. It is up to the
// compositor to visually indicate that the move is taking place, such as
// updating a pointer cursor, during the move. There is no guarantee
// that the device focus will return when the move is completed.
func (S *Toplevel) Move(seat wl.Seat, serial uint32) {
	O, C, M, D := wire.Prologue(*S)
	M.WriteUint(wire.Unwrap(seat).Id())
	M.WriteUint(serial)
	wire.Write(C, O, M, 5, nil)
	if D {
		wire.DebugRequest(O, "move", wire.Unwrap(seat), serial)
	}
}

// # Start an interactive resize
//
// Start a user-driven, interactive resize of the surface.
//
// This request must be used in response to some sort of user action
// like a button press, key press, or touch down event. The passed
// serial is used to determine the type of interactive resize (touch,
// pointer, etc).
//
// The server may ignore resize requests depending on the state of
// the surface (e.g. fullscreen or maximized).
//
// If triggered, the client will receive configure events with the
// "resize" state enum value and the expected sizes. See the "resize"
// enum value for more details about what is required. The client
// must also acknowledge configure events using "ack_configure". After
// the resize is completed, the client will receive another "configure"
// event without the resize state.
//
// If triggered, the surface also will lose the focus of the device
// (wl_pointer, wl_touch, etc) used for the resize. It is up to the
// compositor to visually indicate that the resize is taking place,
// such as updating a pointer cursor, during the resize. There is no
// guarantee that the device focus will return when the resize is
// completed.
//
// The edges parameter specifies how the surface should be resized, and
// is one of the values of the resize_edge enum. Values not matching
// a variant of the enum will cause the invalid_resize_edge protocol error.
// The compositor may use this information to update the surface position
// for example when dragging the top left corner. The compositor may also
// use this information to adapt its behavior, e.g. choose an appropriate
// cursor image.
func (S *Toplevel) Resize(seat wl.Seat, serial uint32, edges ToplevelResizeEdge) {
	O, C, M, D := wire.Prologue(*S)
	M.WriteUint(wire.Unwrap(seat).Id())
	M.WriteUint(serial)
	M.WriteUint(uint32(edges))
	wire.Write(C, O, M, 6, nil)
	if D {
		wire.DebugRequest(O, "resize", wire.Unwrap(seat), serial, uint32(edges))
	}
}

// # Set the maximum size
//
// Set a maximum size for the window.
//
// The client can specify a maximum size so that the compositor does
// not try to configure the window beyond this size.
//
// The width and height arguments are in window geometry coordinates.
// See [Surface.SetWindowGeometry].
//
// Values set in this way are double-buffered, see wl_surface.commit.
//
// The compositor can use this information to allow or disallow
// different states like maximize or fullscreen and draw accurate
// animations.
//
// Similarly, a tiling window manager may use this information to
// place and resize client windows in a more effective way.
//
// The client should not rely on the compositor to obey the maximum
// size. The compositor may decide to ignore the values set by the
// client and request a larger size.
//
// If never set, or a value of zero in the request, means that the
// client has no expected maximum size in the given dimension.
// As a result, a client wishing to reset the maximum size
// to an unspecified state can use zero for width and height in the
// request.
//
// Requesting a maximum size to be smaller than the minimum size of
// a surface is illegal and will result in an invalid_size error.
//
// The width and height must be greater than or equal to zero. Using
// strictly negative values for width or height will result in an
// invalid_size error.
func (S *Toplevel) SetMaxSize(width int32, height int32) {
	O, C, M, D := wire.Prologue(*S)
	M.WriteInt(width)
	M.WriteInt(height)
	wire.Write(C, O, M, 7, nil)
	if D {
		wire.DebugRequest(O, "set_max_size", width, height)
	}
}

// # Set the minimum size
//
// Set a minimum size for the window.
//
// The client can specify a minimum size so that the compositor does
// not try to configure the window below this size.
//
// The width and height arguments are in window geometry coordinates.
// See [Surface.SetWindowGeometry].
//
// Values set in this way are double-buffered, see wl_surface.commit.
//
// The compositor can use this information to allow or disallow
// different states like maximize or fullscreen and draw accurate
// animations.
//
// Similarly, a tiling window manager may use this information to
// place and resize client windows in a more effective way.
//
// The client should not rely on the compositor to obey the minimum
// size. The compositor may decide to ignore the values set by the
// client and request a smaller size.
//
// If never set, or a value of zero in the request, means that the
// client has no expected minimum size in the given dimension.
// As a result, a client wishing to reset the minimum size
// to an unspecified state can use zero for width and height in the
// request.
//
// Requesting a minimum size to be larger than the maximum size of
// a surface is illegal and will result in an invalid_size error.
//
// The width and height must be greater than or equal to zero. Using
// strictly negative values for width and height will result in an
// invalid_size error.
func (S *Toplevel) SetMinSize(width int32, height int32) {
	O, C, M, D := wire.Prologue(*S)
	M.WriteInt(width)
	M.WriteInt(height)
	wire.Write(C, O, M, 8, nil)
	if D {
		wire.DebugRequest(O, "set_min_size", width, height)
	}
}

// # Maximize the window
//
// Maximize the surface.
//
// After requesting that the surface should be maximized, the compositor
// will respond by emitting a configure event. Whether this configure
// actually sets the window maximized is subject to compositor policies.
// The client must then update its content, drawing in the configured
// state. The client must also acknowledge the configure when committing
// the new content (see ack_configure).
//
// It is up to the compositor to decide how and where to maximize the
// surface, for example which output and what region of the screen should
// be used.
//
// If the surface was already maximized, the compositor will still emit
// a configure event with the "maximized" state.
//
// If the surface is in a fullscreen state, this request has no direct
// effect. It may alter the state the surface is returned to when
// unmaximized unless overridden by the compositor.
func (S *Toplevel) SetMaximized() {
	O, C, M, D := wire.Prologue(*S)
	wire.Write(C, O, M, 9, nil)
	if D {
		wire.DebugRequest(O, "set_maximized")
	}
}

// # Unmaximize the window
//
// Unmaximize the surface.
//
// After requesting that the surface should be unmaximized, the compositor
// will respond by emitting a configure event. Whether this actually
// un-maximizes the window is subject to compositor policies.
// If available and applicable, the compositor will include the window
// geometry dimensions the window had prior to being maximized in the
// configure event. The client must then update its content, drawing it in
// the configured state. The client must also acknowledge the configure
// when committing the new content (see ack_configure).
//
// It is up to the compositor to position the surface after it was
// unmaximized; usually the position the surface had before maximizing, if
// applicable.
//
// If the surface was already not maximized, the compositor will still
// emit a configure event without the "maximized" state.
//
// If the surface is in a fullscreen state, this request has no direct
// effect. It may alter the state the surface is returned to when
// unmaximized unless overridden by the compositor.
func (S *Toplevel) UnsetMaximized() {
	O, C, M, D := wire.Prologue(*S)
	wire.Write(C, O, M, 10, nil)
	if D {
		wire.DebugRequest(O, "unset_maximized")
	}
}

// # Set the window as fullscreen on an output
//
// Make the surface fullscreen.
//
// After requesting that the surface should be fullscreened, the
// compositor will respond by emitting a configure event. Whether the
// client is actually put into a fullscreen state is subject to compositor
// policies. The client must also acknowledge the configure when
// committing the new content (see ack_configure).
//
// The output passed by the request indicates the client's preference as
// to which display it should be set fullscreen on. If this value is NULL,
// it's up to the compositor to choose which display will be used to map
// this surface.
//
// If the surface doesn't cover the whole output, the compositor will
// position the surface in the center of the output and compensate with
// border fill covering the rest of the output. The content of the
// border fill is undefined, but should be assumed to be in some way that
// attempts to blend into the surrounding area (e.g. solid black).
//
// If the fullscreened surface is not opaque, the compositor must make
// sure that other screen content not part of the same surface tree (made
// up of subsurfaces, popups or similarly coupled surfaces) are not
// visible below the fullscreened surface.
func (S *Toplevel) SetFullscreen(output wl.Output) {
	O, C, M, D := wire.Prologue(*S)
	M.WriteUint(wire.Unwrap(output).Id())
	wire.Write(C, O, M, 11, nil)
	if D {
		wire.DebugRequest(O, "set_fullscreen", wire.Unwrap(output))
	}
}

// # Unset the window as fullscreen
//
// Make the surface no longer fullscreen.
//
// After requesting that the surface should be unfullscreened, the
// compositor will respond by emitting a configure event.
// Whether this actually removes the fullscreen state of the client is
// subject to compositor policies.
//
// Making a surface unfullscreen sets states for the surface based on the following:
// * the state(s) it may have had before becoming fullscreen
// * any state(s) decided by the compositor
// * any state(s) requested by the client while the surface was fullscreen
//
// The compositor may include the previous window geometry dimensions in
// the configure event, if applicable.
//
// The client must also acknowledge the configure when committing the new
// content (see ack_configure).
func (S *Toplevel) UnsetFullscreen() {
	O, C, M, D := wire.Prologue(*S)
	wire.Write(C, O, M, 12, nil)
	if D {
		wire.DebugRequest(O, "unset_fullscreen")
	}
}

// # Set the window as minimized
//
// Request that the compositor minimize your surface. There is no
// way to know if the surface is currently minimized, nor is there
// any way to unset minimization on this surface.
//
// If you are looking to throttle redrawing when minimized, please
// instead use the wl_surface.frame event for this, as this will
// also work with live previews on windows in Alt-Tab, Expose or
// similar compositor features.
func (S *Toplevel) SetMinimized() {
	O, C, M, D := wire.Prologue(*S)
	wire.Write(C, O, M, 13, nil)
	if D {
		wire.DebugRequest(O, "set_minimized")
	}
}

type ToplevelError int32

const (
	ToplevelErrorInvalidResizeEdge ToplevelError = 0
	ToplevelErrorInvalidParent     ToplevelError = 1
	ToplevelErrorInvalidSize       ToplevelError = 2
)

const strToplevelError = "invalid_resize_edgeinvalid_parentinvalid_size"

var idxToplevelError = [...]uint32{0, 19, 33, 45}

func (v ToplevelError) String() string {
	return wire.FmtEnumIntArr("ToplevelError", strToplevelError, idxToplevelError[:], int32(v))
}

// # Edge values for resizing
//
// These values are used to indicate which edge of a surface
// is being dragged in a resize operation.
type ToplevelResizeEdge int32

const (
	ToplevelResizeEdgeNone        ToplevelResizeEdge = 0
	ToplevelResizeEdgeTop         ToplevelResizeEdge = 1
	ToplevelResizeEdgeBottom      ToplevelResizeEdge = 2
	ToplevelResizeEdgeLeft        ToplevelResizeEdge = 4
	ToplevelResizeEdgeTopLeft     ToplevelResizeEdge = 5
	ToplevelResizeEdgeBottomLeft  ToplevelResizeEdge = 6
	ToplevelResizeEdgeRight       ToplevelResizeEdge = 8
	ToplevelResizeEdgeTopRight    ToplevelResizeEdge = 9
	ToplevelResizeEdgeBottomRight ToplevelResizeEdge = 10
)

const strToplevelResizeEdge = "nonetopbottomlefttop_leftbottom_leftrighttop_rightbottom_right"

var mapToplevelResizeEdge = map[int32]string{0: strToplevelResizeEdge[0:4], 1: strToplevelResizeEdge[4:7], 2: strToplevelResizeEdge[7:13], 4: strToplevelResizeEdge[13:17], 5: strToplevelResizeEdge[17:25], 6: strToplevelResizeEdge[25:36], 8: strToplevelResizeEdge[36:41], 9: strToplevelResizeEdge[41:50], 10: strToplevelResizeEdge[50:62]}

func (v ToplevelResizeEdge) String() string {
	return wire.FmtEnumIntMap("ToplevelResizeEdge", mapToplevelResizeEdge, int32(v))
}

// # Types of state on the surface
//
// The different state values used on the surface. This is designed for
// state values like maximized, fullscreen. It is paired with the
// configure event to ensure that both the client and the compositor
// setting the state can be synchronized.
//
// States set in this way are double-buffered, see wl_surface.commit.
type ToplevelState int32

const (

	// # The surface is maximized
	//
	// The surface is maximized. The window geometry specified in the configure
	// event must be obeyed by the client, or the xdg_wm_base.invalid_surface_state
	// error is raised.
	//
	// The client should draw without shadow or other
	// decoration outside of the window geometry.
	ToplevelStateMaximized ToplevelState = 1

	// # The surface is fullscreen
	//
	// The surface is fullscreen. The window geometry specified in the
	// configure event is a maximum; the client cannot resize beyond it. For
	// a surface to cover the whole fullscreened area, the geometry
	// dimensions must be obeyed by the client. For more details, see
	// [Toplevel.SetFullscreen].
	ToplevelStateFullscreen ToplevelState = 2

	// # The surface is being resized
	//
	// The surface is being resized. The window geometry specified in the
	// configure event is a maximum; the client cannot resize beyond it.
	// Clients that have aspect ratio or cell sizing configuration can use
	// a smaller size, however.
	ToplevelStateResizing ToplevelState = 3

	// # The surface is now activated
	//
	// Client window decorations should be painted as if the window is
	// active. Do not assume this means that the window actually has
	// keyboard or pointer focus.
	ToplevelStateActivated ToplevelState = 4

	// # The surface’s left edge is tiled
	//
	// The window is currently in a tiled layout and the left edge is
	// considered to be adjacent to another part of the tiling grid.
	//
	// The client should draw without shadow or other decoration outside of
	// the window geometry on the left edge.
	ToplevelStateTiledLeft ToplevelState = 5

	// # The surface’s right edge is tiled
	//
	// The window is currently in a tiled layout and the right edge is
	// considered to be adjacent to another part of the tiling grid.
	//
	// The client should draw without shadow or other decoration outside of
	// the window geometry on the right edge.
	ToplevelStateTiledRight ToplevelState = 6

	// # The surface’s top edge is tiled
	//
	// The window is currently in a tiled layout and the top edge is
	// considered to be adjacent to another part of the tiling grid.
	//
	// The client should draw without shadow or other decoration outside of
	// the window geometry on the top edge.
	ToplevelStateTiledTop ToplevelState = 7

	// # The surface’s bottom edge is tiled
	//
	// The window is currently in a tiled layout and the bottom edge is
	// considered to be adjacent to another part of the tiling grid.
	//
	// The client should draw without shadow or other decoration outside of
	// the window geometry on the bottom edge.
	ToplevelStateTiledBottom ToplevelState = 8

	// # Surface repaint is suspended
	//
	// The surface is currently not ordinarily being repainted; for
	// example because its content is occluded by another window, or its
	// outputs are switched off due to screen locking.
	ToplevelStateSuspended ToplevelState = 9

	// # The surface’s left edge is constrained
	//
	// The left edge of the window is currently constrained, meaning it
	// shouldn't attempt to resize from that edge. It can for example mean
	// it's tiled next to a monitor edge on the constrained side of the
	// window.
	ToplevelStateConstrainedLeft ToplevelState = 10

	// # The surface’s right edge is constrained
	//
	// The right edge of the window is currently constrained, meaning it
	// shouldn't attempt to resize from that edge. It can for example mean
	// it's tiled next to a monitor edge on the constrained side of the
	// window.
	ToplevelStateConstrainedRight ToplevelState = 11

	// # The surface’s top edge is constrained
	//
	// The top edge of the window is currently constrained, meaning it
	// shouldn't attempt to resize from that edge. It can for example mean
	// it's tiled next to a monitor edge on the constrained side of the
	// window.
	ToplevelStateConstrainedTop ToplevelState = 12

	// # The surface’s bottom edge is constrained
	//
	// The bottom edge of the window is currently constrained, meaning it
	// shouldn't attempt to resize from that edge. It can for example mean
	// it's tiled next to a monitor edge on the constrained side of the
	// window.
	ToplevelStateConstrainedBottom ToplevelState = 13
)

const strToplevelState = "maximizedfullscreenresizingactivatedtiled_lefttiled_righttiled_toptiled_bottomsuspendedconstrained_leftconstrained_rightconstrained_topconstrained_bottom"

var mapToplevelState = map[int32]string{1: strToplevelState[0:9], 2: strToplevelState[9:19], 3: strToplevelState[19:27], 4: strToplevelState[27:36], 5: strToplevelState[36:46], 6: strToplevelState[46:57], 7: strToplevelState[57:66], 8: strToplevelState[66:78], 9: strToplevelState[78:87], 10: strToplevelState[87:103], 11: strToplevelState[103:120], 12: strToplevelState[120:135], 13: strToplevelState[135:153]}

func (v ToplevelState) String() string {
	return wire.FmtEnumIntMap("ToplevelState", mapToplevelState, int32(v))
}

type ToplevelWmCapabilities int32

const (
	ToplevelWmCapabilitiesWindowMenu ToplevelWmCapabilities = 1
	ToplevelWmCapabilitiesMaximize   ToplevelWmCapabilities = 2
	ToplevelWmCapabilitiesFullscreen ToplevelWmCapabilities = 3
	ToplevelWmCapabilitiesMinimize   ToplevelWmCapabilities = 4
)

const strToplevelWmCapabilities = "window_menumaximizefullscreenminimize"

var mapToplevelWmCapabilities = map[int32]string{1: strToplevelWmCapabilities[0:11], 2: strToplevelWmCapabilities[11:19], 3: strToplevelWmCapabilities[19:29], 4: strToplevelWmCapabilities[29:37]}

func (v ToplevelWmCapabilities) String() string {
	return wire.FmtEnumIntMap("ToplevelWmCapabilities", mapToplevelWmCapabilities, int32(v))
}

// # Short-lived, popup surfaces for menus
//
// A popup surface is a short-lived, temporary surface. It can be used to
// implement for example menus, popovers, tooltips and other similar user
// interface concepts.
//
// A popup can be made to take an explicit grab. See [Popup.Grab] for
// details.
//
// When the popup is dismissed, a popup_done event will be sent out, and at
// the same time the surface will be unmapped. See the [PopupListener.PopupDone]
// event for details.
//
// Explicitly destroying the [Popup] object will also dismiss the popup and
// unmap the surface. Clients that want to dismiss the popup when another
// surface of their own is clicked should dismiss the popup using the destroy
// request.
//
// A newly created [Popup] will be stacked on top of all previously created
// [Popup] surfaces associated with the same [Toplevel].
//
// The parent of an [Popup] must be mapped (see the [Surface]
// description) before the [Popup] itself.
//
// The client must call wl_surface.commit on the corresponding wl_surface
// for the [Popup] state to take effect.
type Popup wire.Wrapper[popup]

type popup struct{}

func (popup) Interface() *wire.Interface {
	return &popupIface
}

var popupIface = wire.Interface{
	Name:       "xdg_popup",
	Dispatcher: &PopupListener{},
	ErrorStr:   func(v uint32) string { return PopupError(v).String() },
	NumFd:      []int{0, 0, 0},
}

// SetListener sets the listener for events received by the [Popup].
func (S *Popup) SetListener(l *PopupListener) {
	if l == nil {
		wire.Unwrap(*S).SetDispatcher(popupIface.Dispatcher)
	} else {
		wire.Unwrap(*S).SetDispatcher(l)
	}
}

type PopupListener struct {
	// Unkeyed initialization is prohibited.
	_ struct{}

	// # Configure the popup surface
	//
	// This event asks the popup surface to configure itself given the
	// configuration. The configured state should not be applied immediately.
	// See [SurfaceListener.Configure] for details.
	//
	// The x and y arguments represent the position the popup was placed at
	// given the [Positioner] rule, relative to the upper left corner of the
	// window geometry of the parent surface.
	//
	// For version 2 or older, the configure event for an [Popup] is only
	// ever sent once for the initial configuration. Starting with version 3,
	// it may be sent again if the popup is setup with an [Positioner] with
	// set_reactive requested, or in response to [Popup.Reposition] requests.
	Configure func(self Popup, x int32, y int32, width int32, height int32) error

	// # Popup interaction is done
	//
	// The popup_done event is sent out when a popup is dismissed by the
	// compositor. The client should destroy the [Popup] object at this
	// point.
	PopupDone func(self Popup) error

	// # Signal the completion of a repositioned request
	//
	// The repositioned event is sent as part of a popup configuration
	// sequence, together with [PopupListener.Configure] and lastly
	// [SurfaceListener.Configure] to notify the completion of a reposition request.
	//
	// The repositioned event is to notify about the completion of a
	// [Popup.Reposition] request. The token argument is the token passed
	// in the [Popup.Reposition] request.
	//
	// Immediately after this event is emitted, [PopupListener.Configure] and
	// [SurfaceListener.Configure] will be sent with the updated size and position,
	// as well as a new configure serial.
	//
	// The client should optionally update the content of the popup, but must
	// acknowledge the new popup configuration for the new position to take
	// effect. See [Surface.AckConfigure] for details.
	Repositioned func(self Popup, token uint32) error
}

func (S *PopupListener) Dispatch(O *wire.Object, M wire.Message, D bool) error {
	if err := M.BoundsCheck(wire.HeaderSize); err != nil {
		return err
	}
	switch M.ReadHeader().Op() {
	case 0:
		if err := M.BoundsCheck(16); err != nil {
			return err
		}
		x := M.ReadInt()
		y := M.ReadInt()
		width := M.ReadInt()
		height := M.ReadInt()
		F := S.Configure
		if D {
			wire.DebugEvent(O, F == nil, "configure", x, y, width, height)
		}
		if F != nil {
			return F(wire.Wrap[Popup](O), x, y, width, height)
		}
	case 1:
		F := S.PopupDone
		if D {
			wire.DebugEvent(O, F == nil, "popup_done")
		}
		if F != nil {
			return F(wire.Wrap[Popup](O))
		}
	case 2:
		if err := M.BoundsCheck(4); err != nil {
			return err
		}
		token := M.ReadUint()
		F := S.Repositioned
		if D {
			wire.DebugEvent(O, F == nil, "repositioned", token)
		}
		if F != nil {
			return F(wire.Wrap[Popup](O), token)
		}
	default:
		return wire.ErrOpInvalid
	}
	return nil
}

// # Remove Popup interface
//
// This destroys the popup. Explicitly destroying the [Popup]
// object will also dismiss the popup, and unmap the surface.
//
// If this [Popup] is not the "topmost" popup, the
// xdg_wm_base.not_the_topmost_popup protocol error will be sent.
func (S *Popup) Destroy() {
	O, C, M, D := wire.Prologue(*S)
	wire.Write(C, O, M, 0, nil)
	if D {
		wire.DebugRequest(O, "destroy")
	}
}

// # Make the popup take an explicit grab
//
// This request makes the created popup take an explicit grab. An explicit
// grab will be dismissed when the user dismisses the popup, or when the
// client destroys the [Popup]. This can be done by the user clicking
// outside the surface, using the keyboard, or even locking the screen
// through closing the lid or a timeout.
//
// If the compositor denies the grab, the popup will be immediately
// dismissed.
//
// This request must be used in response to some sort of user action like a
// button press, key press, or touch down event. The serial number of the
// event should be passed as 'serial'.
//
// The parent of a grabbing popup must either be an [Toplevel] surface or
// another [Popup] with an explicit grab. If the parent is another
// [Popup] it means that the popups are nested, with this popup now being
// the topmost popup.
//
// Nested popups must be destroyed in the reverse order they were created
// in, e.g. the only popup you are allowed to destroy at all times is the
// topmost one.
//
// When compositors choose to dismiss a popup, they may dismiss every
// nested grabbing popup as well. When a compositor dismisses popups, it
// will follow the same dismissing order as required from the client.
//
// If the topmost grabbing popup is destroyed, the grab will be returned to
// the parent of the popup, if that parent previously had an explicit grab.
//
// If the parent is a grabbing popup which has already been dismissed, this
// popup will be immediately dismissed. If the parent is a popup that did
// not take an explicit grab, an error will be raised.
//
// During a popup grab, the client owning the grab will receive pointer
// and touch events for all their surfaces as normal (similar to an
// "owner-events" grab in X11 parlance), while the top most grabbing popup
// will always have keyboard focus.
func (S *Popup) Grab(seat wl.Seat, serial uint32) {
	O, C, M, D := wire.Prologue(*S)
	M.WriteUint(wire.Unwrap(seat).Id())
	M.WriteUint(serial)
	wire.Write(C, O, M, 1, nil)
	if D {
		wire.DebugRequest(O, "grab", wire.Unwrap(seat), serial)
	}
}

// # Recalculate the popup's location
//
// Reposition an already-mapped popup. The popup will be placed given the
// details in the passed [Positioner] object, and a
// [PopupListener.Repositioned] followed by [PopupListener.Configure] and
// [SurfaceListener.Configure] will be emitted in response. Any parameters set
// by the previous positioner will be discarded.
//
// The passed token will be sent in the corresponding
// [PopupListener.Repositioned] event. The new popup position will not take
// effect until the corresponding configure event is acknowledged by the
// client. See [PopupListener.Repositioned] for details. The token itself is
// opaque, and has no other special meaning.
//
// If multiple reposition requests are sent, the compositor may skip all
// but the last one.
//
// If the popup is repositioned in response to a configure event for its
// parent, the client should send an [Positioner.SetParentConfigure]
// and possibly an [Positioner.SetParentSize] request to allow the
// compositor to properly constrain the popup.
//
// If the popup is repositioned together with a parent that is being
// resized, but not in response to a configure event, the client should
// send an [Positioner.SetParentSize] request.
func (S *Popup) Reposition(positioner Positioner, token uint32) {
	O, C, M, D := wire.Prologue(*S)
	M.WriteUint(wire.Unwrap(positioner).Id())
	M.WriteUint(token)
	wire.Write(C, O, M, 2, nil)
	if D {
		wire.DebugRequest(O, "reposition", wire.Unwrap(positioner), token)
	}
}

type PopupError int32

const (
	PopupErrorInvalidGrab PopupError = 0
)

const strPopupError = "invalid_grab"

var idxPopupError = [...]uint32{0, 12}

func (v PopupError) String() string {
	return wire.FmtEnumIntArr("PopupError", strPopupError, idxPopupError[:], int32(v))
}
