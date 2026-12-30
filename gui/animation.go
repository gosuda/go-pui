// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/easing.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/elements/animation.rs

package gui

import (
	"maps"
	"time"
)

// Animation describes how an element made with Animate changes over time.
type Animation struct {
	// Duration is the time from start to end.
	Duration time.Duration
	// Repeat starts the animation again each time it ends.
	Repeat bool
	// Easing changes the progress, which goes from 0 to 1. Its result can be
	// outside that range. Nil means a constant speed.
	Easing func(t float32) float32
}

// Animate returns an element that render builds again for every frame of an
// animation. T is the progress, from 0 to 1, after the easing.
//
// The animation starts when the element first appears, and starts again if it
// was gone for a frame or gets another id. An empty id means its place among
// the parent's children.
//
// If the user has asked the system to reduce motion, the element does not move:
// it shows its end, or its start if the animation repeats.
func Animate(id string, animation Animation, render func(t float32) Element) Element {
	return &animated{id, animation, render}
}

type animated struct {
	id        string
	animation Animation
	render    func(t float32) Element
}

func (a *animated) build(b builder) box {
	b.key, b.index = b.key.child(a.id, b.index), 0
	var elapsed time.Duration
	still := true
	if b.window != nil {
		elapsed = b.window.animations.elapsed(b.key)
		still = b.window.animations.reduced
	}
	t, running := a.animation.progress(elapsed, still)
	if running {
		b.window.animations.running = true
	}
	if a.animation.Easing != nil {
		t = a.animation.Easing(t)
	}
	return a.render(t).build(b)
}

// progress returns the progress before easing, and whether it still changes.
func (a Animation) progress(elapsed time.Duration, still bool) (t float32, running bool) {
	switch {
	case a.Repeat && (still || a.Duration <= 0):
		return 0, false
	case a.Repeat:
		elapsed %= a.Duration
	case still || elapsed >= a.Duration:
		return 1, false
	}
	return float32(float64(elapsed) / float64(a.Duration)), true
}

// animations holds the animations that a window shows.
type animations struct {
	started map[elementKey]time.Time
	shown   map[elementKey]bool // in the current frame
	now     time.Time           // the same for the whole frame
	reduced bool                // the user wants less motion
	running bool                // the current frame needs another one

	next     time.Duration // until a visible GIF changes, or 0
	stopNext func()        // nil unless a frame is scheduled for that
}

func (a *animations) beginFrame(reduced bool) {
	a.now, a.reduced, a.running, a.next = time.Now(), reduced, false, 0
	clear(a.shown)
}

// endFrame forgets the animations that the frame did not show.
func (a *animations) endFrame() {
	maps.DeleteFunc(a.started, func(key elementKey, _ time.Time) bool { return !a.shown[key] })
}

func (a *animations) elapsed(key elementKey) time.Duration {
	if a.started == nil {
		a.started, a.shown = make(map[elementKey]time.Time), make(map[elementKey]bool)
	}
	a.shown[key] = true
	start, ok := a.started[key]
	if !ok {
		start = a.now
		a.started[key] = start
	}
	return a.now.Sub(start)
}

// EaseIn starts slowly.
func EaseIn(t float32) float32 { return t * t }

// EaseInOut starts and ends slowly.
func EaseInOut(t float32) float32 {
	if t < 0.5 {
		return 2 * t * t
	}
	return 1 - 2*(1-t)*(1-t)
}

// EaseOut starts quickly and slows down to a stop.
func EaseOut(t float32) float32 {
	rest := 1 - t
	return 1 - rest*rest*rest*rest*rest
}

// ThereAndBack runs easing forward in the first half and backward in the second.
func ThereAndBack(easing func(t float32) float32) func(t float32) float32 {
	return func(t float32) float32 {
		if t < 0.5 {
			return easing(2 * t)
		}
		return easing(2 * (1 - t))
	}
}
