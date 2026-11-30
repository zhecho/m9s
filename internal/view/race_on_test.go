//go:build race

package view

// raceEnabled is true under -race, which slows code several times: timing
// checks mean nothing there.
const raceEnabled = true
