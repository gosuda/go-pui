package gui

import "reflect"

// global holds the only value of type G in an app.
type global[G any] struct {
	entityState
	value G
}

func (cx *App) global[G any]() *global[G] {
	key := reflect.TypeFor[G]()
	if g, ok := cx.globals[key]; ok {
		return g.(*global[G])
	}
	g := &global[G]{}
	if cx.globals == nil {
		cx.globals = make(map[reflect.Type]any)
	}
	cx.globals[key] = g
	return g
}

// Global returns the app's value of type G, such as a theme or settings. It is
// the zero value until SetGlobal or UpdateGlobal changes it. A window that reads
// a global while it renders is drawn again when the global changes.
//
// Globals are found by their type, so define a type for each of them.
func (cx *App) Global[G any]() G {
	g := cx.global[G]()
	cx.access(&g.entityState)
	return g.value
}

// SetGlobal replaces the app's value of type G and tells its observers.
func (cx *App) SetGlobal[G any](value G) {
	cx.UpdateGlobal(func(g *G) { *g = value })
}

// UpdateGlobal calls fn to change the app's value of type G, and then tells its
// observers. fn must not keep the pointer.
func (cx *App) UpdateGlobal[G any](fn func(value *G)) {
	g := cx.global[G]()
	fn(&g.value)
	cx.notify(&g.entityState)
}

// ObserveGlobal calls fn whenever the global of type G changes. Changes during
// one callback are combined.
func (cx *App) ObserveGlobal[G any](fn func(cx *App)) *Subscription {
	g := cx.global[G]()
	return cx.subscribe(&g.entityState, &g.observers, nil, func(any) { fn(cx) })
}

// ObserveGlobal calls fn whenever the global of type G changes, until the entity
// is released. Changes during one callback are combined.
func (cx *Context[T]) ObserveGlobal[G any](fn func(this *T, cx *Context[T])) *Subscription {
	this, g := cx.entity, cx.global[G]()
	return cx.subscribe(&g.entityState, &g.observers, &this.ref.entityState, func(any) { this.Update(cx.App, fn) })
}
