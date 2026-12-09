//go:build !darwin && !linux && !windows

package origin

func ttyOf(int) string { return "" }

func ancestors(pid, limit int) []int { return []int{pid} }

func processName(int) string   { return "" }
func processArgs(int) []string { return nil }
