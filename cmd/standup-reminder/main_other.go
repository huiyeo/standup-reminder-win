//go:build !windows

package main

import "fmt"

func main() {
	fmt.Println("StandUpReminder is a Windows-native application. Build with GOOS=windows GOARCH=amd64.")
}
