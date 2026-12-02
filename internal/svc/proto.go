// Package svc is wingo-svc, the privileged half of wingo: it reads
// sensors that need administrator rights and answers the UI over a
// named pipe, one JSON line per request.
package svc

const PipeName = `\\.\pipe\wingo-svc`

// Reading is the answer to a "sensors" request.
type Reading struct {
	CPUTemp float64 `json:"cpuTemp,omitempty"` // °C
	Err     string  `json:"err,omitempty"`
}
