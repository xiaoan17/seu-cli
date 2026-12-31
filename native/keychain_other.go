//go:build !darwin

package native

func nonInteractive(k keys) keys { return k }
