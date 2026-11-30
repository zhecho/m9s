package ui

// RenderBusy draws the busy cell now (tests; the spinner goroutine does it
// in the app).
func (sb *StatusBar) RenderBusy() { sb.renderBusy() }

// BusyCellText is the busy cell's text as drawn, without colour tags.
func (sb *StatusBar) BusyCellText() string { return sb.busyCell.GetText(true) }

// FlashWidth is the flash cell's width as last laid out.
func (sb *StatusBar) FlashWidth() int { _, _, w, _ := sb.flash.GetRect(); return w }
