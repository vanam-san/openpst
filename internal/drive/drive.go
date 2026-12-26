// Package drive tells what kind of drive a file is on.
package drive

// Kinds of drive.
const (
	SSD     = "SSD"
	Hard    = "Hard drive"
	Network = "Network"
	Unknown = "Drive"
)

// Info describes the drive a path is on. Two paths with the same ID share one physical drive.
type Info struct {
	ID   string `json:"-"`
	Name string `json:"name"` // such as "D:"
	Kind string `json:"kind"`
}
