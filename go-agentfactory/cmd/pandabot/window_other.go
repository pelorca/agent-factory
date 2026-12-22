//go:build !windows

package main

// Fora do Windows, a janela nativa (WKWebView no macOS) exige CGO e
// build na própria máquina; até lá, abre no navegador padrão.
func openWindow(url string) bool { return false }
