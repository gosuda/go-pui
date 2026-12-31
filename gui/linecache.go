package gui

import (
	"strconv"

	"github.com/gosuda/go-pui/internal/text"
)

type lineKey struct {
	text string
	font text.Font
	size float32

	changes string // describes the font changes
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

// reset drops all lines, as a family name may stand for another font now.
func (c *lineCache) reset() {
	clear(c.current)
	clear(c.previous)
}

func (c *lineCache) Shape(s string, font text.Font, size float32, changes ...text.FontChange) *text.Line {
	key := lineKey{text: s, font: font, size: size}
	if len(changes) > 0 {
		var b []byte
		for _, change := range changes {
			b = strconv.AppendInt(b, int64(change.Start), 10)
			b = strconv.AppendQuote(b, change.Font.Family)
			b = strconv.AppendFloat(b, float64(change.Font.Weight), 'g', -1, 32)
			b = strconv.AppendBool(b, change.Font.Italic)
			b = append(b, change.Font.Features...)
		}
		key.changes = string(b)
	}
	if line, ok := c.current[key]; ok {
		return line
	}
	line, ok := c.previous[key]
	if !ok {
		line = c.textSystem.Shape(s, font, size, changes...)
	}
	c.current[key] = line
	return line
}
