//go:build windows

package main

import "github.com/jchv/go-webview2"

// Janela nativa com o HTML embutido via WebView2 (Edge), sem navegador.
func openWindow(url string) bool {
	w := webview2.NewWithOptions(webview2.WebViewOptions{
		Debug: false,
		WindowOptions: webview2.WindowOptions{
			Title:  "PandaBot",
			Width:  1280,
			Height: 880,
			Center: true,
		},
	})
	if w == nil {
		return false
	}
	defer w.Destroy()
	w.Navigate(url)
	w.Run()
	return true
}
