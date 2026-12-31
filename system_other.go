//go:build !linux

package main

import "github.com/wailsapp/wails/v3/pkg/application"

// prepareWebView solo hace falta en Linux.
func prepareWebView() {}

func openPage(address string) error { return application.Get().Browser.OpenURL(address) }
