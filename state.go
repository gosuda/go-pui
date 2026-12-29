// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/app.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/app/context.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/app/entity_map.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/subscription.rs

package gpui

import "slices"

// AppContext is an *App or a *Context.
type AppContext interface{ app() *App }

func (cx *App) app() *App { return cx }

// Entity is a handle to state of type T. Copies refer to the same state, and
// two handles are equal if they do.
//
// The garbage collector frees the memory of an entity, but it does not end its
// subscriptions. Call Release when an entity that observes others is no longer
// needed. Closing a window releases its root view.
type Entity[T any] struct{ ref *entity[T] }

type entity[T any] struct {
	entityState
	value *T
}

type entityState struct {
	observers []*Subscription
	listeners []*Subscription
	releases  []*Subscription
	owned     map[*Subscription]struct{} // made by this entity on others
	windows   map[*Window]struct{}       // windows whose last frame used it
	notifying bool                       // a notification is queued
	released  bool
}

// New creates an entity from the state that build returns. Build can already
// subscribe to other entities.
func (cx *App) New[T any](build func(cx *Context[T]) *T) Entity[T] {
	e := Entity[T]{&entity[T]{}}
	e.ref.value = build(e.context(cx))
	cx.access(&e.ref.entityState)
	return e
}

func (e Entity[T]) context(cx *App) *Context[T] { return &Context[T]{App: cx, entity: e} }

// Read returns the entity's state. A window that reads an entity while it
// renders is drawn again when the entity notifies. Use Update to change it.
func (e Entity[T]) Read(cx AppContext) *T {
	cx.app().access(&e.ref.entityState)
	if e.ref.value == nil {
		panic("gpui: entity used before New returned")
	}
	return e.ref.value
}

// Update calls fn with the entity's state and context. Observers only hear of
// the change if fn calls Notify.
func (e Entity[T]) Update(cx AppContext, fn func(this *T, cx *Context[T])) {
	fn(e.Read(cx), e.context(cx.app()))
}

// Release ends the entity's subscriptions and those of others to it, then
// runs its release callbacks. Its state stays readable, but it no longer
// notifies or emits. Releasing it again does nothing.
func (e Entity[T]) Release(cx AppContext) {
	s := &e.ref.entityState
	if s.released {
		return
	}
	s.released = true
	for sub := range s.owned {
		sub.Cancel()
	}
	for _, sub := range slices.Concat(s.observers, s.listeners) {
		sub.Cancel()
	}
	cx.app().push(func() {
		call(s.releases, nil)
		for _, sub := range slices.Clone(s.releases) {
			sub.Cancel()
		}
	})
}

// Context gives access to the app while working with one entity.
type Context[T any] struct {
	*App
	entity Entity[T]
}

// Entity returns the handle of the context's entity.
func (cx *Context[T]) Entity() Entity[T] { return cx.entity }

// Notify tells observers that the entity changed, and redraws the windows that
// show it. Observers run once after the current callback, however often it
// notifies. While a window renders, notifying an entity it shows does nothing.
func (cx *Context[T]) Notify() { cx.notify(&cx.entity.ref.entityState) }

// Emit sends event to the entity's subscribers after the current callback.
func (cx *Context[T]) Emit(event any) {
	s := &cx.entity.ref.entityState
	cx.push(func() { call(s.listeners, event) })
}

// Observe calls fn whenever e notifies, until either entity is released.
func (cx *Context[T]) Observe[W any](e Entity[W], fn func(this *T, observed Entity[W], cx *Context[T])) *Subscription {
	this := cx.entity
	return cx.subscribe(&e.ref.entityState, &e.ref.observers, &this.ref.entityState, func(any) {
		this.Update(cx.App, func(t *T, cx *Context[T]) { fn(t, e, cx) })
	})
}

// Subscribe calls fn for each event of type E that e emits, until either
// entity is released.
func (cx *Context[T]) Subscribe[W, E any](e Entity[W], fn func(this *T, emitter Entity[W], event E, cx *Context[T])) *Subscription {
	this := cx.entity
	return cx.subscribe(&e.ref.entityState, &e.ref.listeners, &this.ref.entityState, func(event any) {
		if event, ok := event.(E); ok {
			this.Update(cx.App, func(t *T, cx *Context[T]) { fn(t, e, event, cx) })
		}
	})
}

// ObserveRelease calls fn when e is released, unless this entity is released first.
func (cx *Context[T]) ObserveRelease[W any](e Entity[W], fn func(this *T, released Entity[W], cx *Context[T])) *Subscription {
	this := cx.entity
	return cx.observeRelease(&e.ref.entityState, &this.ref.entityState, func(any) {
		this.Update(cx.App, func(t *T, cx *Context[T]) { fn(t, e, cx) })
	})
}

// OnRelease calls fn when the entity is released. Use it to stop goroutines
// and close resources.
func (cx *Context[T]) OnRelease(fn func(this *T, cx *App)) *Subscription {
	e, app := cx.entity, cx.App
	return cx.observeRelease(&e.ref.entityState, nil, func(any) { fn(e.ref.value, app) })
}

// Observe calls fn whenever e notifies, until e is released.
func (cx *App) Observe[W any](e Entity[W], fn func(observed Entity[W], cx *App)) *Subscription {
	return cx.subscribe(&e.ref.entityState, &e.ref.observers, nil, func(any) { fn(e, cx) })
}

// Subscribe calls fn for each event of type E that e emits, until e is released.
func (cx *App) Subscribe[W, E any](e Entity[W], fn func(emitter Entity[W], event E, cx *App)) *Subscription {
	return cx.subscribe(&e.ref.entityState, &e.ref.listeners, nil, func(event any) {
		if event, ok := event.(E); ok {
			fn(e, event, cx)
		}
	})
}

// Subscription is a registered callback.
type Subscription struct {
	call   func(event any)
	list   *[]*Subscription // holds the subscription until it is cancelled
	owner  *entityState     // nil if the app subscribed
	active bool
}

// Cancel stops the callback. Cancelling again does nothing.
func (s *Subscription) Cancel() {
	if s.list == nil {
		return
	}
	*s.list = slices.DeleteFunc(*s.list, func(other *Subscription) bool { return other == s })
	if s.owner != nil {
		delete(s.owner.owned, s)
	}
	s.list, s.call, s.active = nil, nil, false
}

// subscribe adds a callback that misses what was queued before it.
func (cx *App) subscribe(target *entityState, list *[]*Subscription, owner *entityState, fn func(any)) *Subscription {
	s := newSubscription(target, list, owner, fn)
	cx.push(func() { s.active = true })
	return s
}

func (cx *App) observeRelease(target, owner *entityState, fn func(any)) *Subscription {
	s := newSubscription(target, &target.releases, owner, fn)
	s.active = true
	return s
}

func newSubscription(target *entityState, list *[]*Subscription, owner *entityState, fn func(any)) *Subscription {
	if target.released || owner != nil && owner.released {
		return &Subscription{}
	}
	s := &Subscription{call: fn, list: list, owner: owner}
	*list = append(*list, s)
	if owner != nil {
		if owner.owned == nil {
			owner.owned = make(map[*Subscription]struct{})
		}
		owner.owned[s] = struct{}{}
	}
	return s
}

// call runs the active callbacks. They can add and cancel subscriptions.
func call(list []*Subscription, event any) {
	for _, s := range slices.Clone(list) {
		if s.active {
			s.call(event)
		}
	}
}

// update runs fn, and then its effects once the outermost update ends. Every
// callback from the platform goes through it.
func (cx *App) update(fn func()) {
	cx.updates++
	fn()
	if cx.updates == 1 {
		for len(cx.effects) > 0 {
			effect := cx.effects[0]
			cx.effects[0] = nil
			cx.effects = cx.effects[1:]
			effect()
		}
	}
	cx.updates--
}

func (cx *App) push(effect func()) { cx.effects = append(cx.effects, effect) }

func (cx *App) notify(e *entityState) {
	if e.released {
		return
	}
	if len(e.windows) > 0 {
		refreshed := false
		for w := range e.windows {
			if w != cx.drawing {
				w.Refresh()
				refreshed = true
			}
		}
		if !refreshed {
			return
		}
	}
	if e.notifying {
		return
	}
	e.notifying = true
	cx.push(func() {
		e.notifying = false
		call(e.observers, nil)
	})
}

// access records that the window being drawn depends on e.
func (cx *App) access(e *entityState) {
	if cx.drawing != nil {
		cx.drawing.accessed[e] = struct{}{}
	}
}

// track calls draw and records the entities it uses, so that they redraw w
// when they notify.
func (w *Window) track(draw func()) {
	cx := w.app
	outer, before := cx.drawing, w.accessed
	cx.drawing, w.accessed = w, make(map[*entityState]struct{}, len(before))
	draw()
	cx.drawing = outer
	w.untrack(before)
	if w.closed { // draw closed the window
		return
	}
	for e := range w.accessed {
		if e.windows == nil {
			e.windows = make(map[*Window]struct{})
		}
		e.windows[w] = struct{}{}
	}
}

func (w *Window) untrack(entities map[*entityState]struct{}) {
	for e := range entities {
		delete(e.windows, w)
	}
}
