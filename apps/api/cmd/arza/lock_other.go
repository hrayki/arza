//go:build !unix

package main

func lockDataDir(string) (func(), error) {
	return func() {}, nil
}
