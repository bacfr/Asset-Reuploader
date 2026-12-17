package config

import "strings"

type AnimationSpeed struct {
	Name                   string
	InfoStart, InfoMax     int
	UploadStart, UploadMax int
	UploadWorkers, Batches int
}

// AnimationSpeedProfile selects bounded concurrency and pacing for animation jobs.
func AnimationSpeedProfile(value string) AnimationSpeed {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "gentle":
		return AnimationSpeed{"gentle", 100, 100, 420, 420, 24, 6}
	case "fast":
		return AnimationSpeed{"fast", 300, 600, 600, 900, 32, 10}
	default:
		return AnimationSpeed{"balanced", 200, 300, 480, 600, 24, 10}
	}
}
