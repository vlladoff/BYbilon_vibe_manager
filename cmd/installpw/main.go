package main

import (
	"log"
	"github.com/playwright-community/playwright-go"
)

func main() {
	log.Printf("Installing Playwright driver and browsers...")
	
	// Установить драйвер и chromium браузер
	err := playwright.Install(&playwright.RunOptions{
		SkipInstallBrowsers: false,
		Browsers:            []string{"chromium"},
	})
	if err != nil {
		log.Fatalf("playwright install failed: %v", err)
	}
	
	log.Printf("Playwright driver and browsers installed successfully")
}