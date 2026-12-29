package gpui

import "github.com/gosuda/go-pui/internal/text"

type lineKey struct {
	text string
	font text.Font
	size float32
}

// lineCache keeps the lines shaped for the last frame, as most text stays the
// same from one frame to the next. Shaped lines must not be changed.
type lineCache struct {
	textSystem
	current, previous map[lineKey]*text.Line
}

// nextFrame drops the lines that the last frame did not use.
func (c *lineCache) nextFrame(system textSystem) {
	c.textSystem = system
	c.current, c.previous = c.previous, c.current
	clear(c.current)
	if c.current == nil {
		c.current = make(map[lineKey]*text.Line)
	}
}

func (c *lineCache) Shape(s string, font text.Font, size float32) *text.Line {
	key := lineKey{s, font, size}
	if line, ok := c.current[key]; ok {
		return line
	}
	line, ok := c.previous[key]
	if !ok {
		line = c.textSystem.Shape(s, font, size)
	}
	c.current[key] = line
	return line
}
