// check-chromium-storage.go - проверка авторизации Chromium через storageState.json
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/playwright-community/playwright-go"
)

type StorageState struct {
	Cookies []Cookie `json:"cookies"`
}

type Cookie struct {
	Name    string  `json:"name"`
	Domain  string  `json:"domain"`
	Expires float64 `json:"expires"`
}

// checkAuthCookiesExpiry проверяет срок действия авторизационных куки
func checkAuthCookiesExpiry() {
	fmt.Println("🍪 Проверяю срок действия авторизационных куки...")
	
	// Читаем storageState.json
	data, err := os.ReadFile("storageState.json")
	if err != nil {
		log.Printf("⚠️  Не удалось прочитать storageState.json: %v", err)
		return
	}

	var state StorageState
	if err := json.Unmarshal(data, &state); err != nil {
		log.Printf("⚠️  Не удалось парсить storageState.json: %v", err)
		return
	}

	authCookies := []string{"SID", "HSID", "__Secure-1PSID", "__Secure-3PSID", "SAPISID", "__Secure-1PAPISID", "__Secure-3PAPISID"}
	now := time.Now().Unix()
	
	fmt.Printf("⏰ Текущее время: %s\n", time.Now().Format("2006-01-02 15:04:05"))
	fmt.Println()
	
	validCookies := 0
	expiredSoon := 0
	
	for _, cookie := range state.Cookies {
		if strings.Contains(cookie.Domain, "google.com") {
			for _, authCookie := range authCookies {
				if cookie.Name == authCookie {
					if cookie.Expires > 0 {
						expiresTime := time.Unix(int64(cookie.Expires), 0)
						hoursLeft := time.Until(expiresTime).Hours()
						
						if cookie.Expires > float64(now) {
							if hoursLeft > 24*7 { // больше недели
								fmt.Printf("✅ %s: действительна еще %.0f дней (до %s)\n", 
									cookie.Name, hoursLeft/24, expiresTime.Format("2006-01-02 15:04"))
								validCookies++
							} else if hoursLeft > 24 { // больше дня
								fmt.Printf("⚠️  %s: действительна еще %.1f дней (до %s)\n", 
									cookie.Name, hoursLeft/24, expiresTime.Format("2006-01-02 15:04"))
								validCookies++
								expiredSoon++
							} else if hoursLeft > 1 { // больше часа
								fmt.Printf("🚨 %s: истекает через %.1f часов (в %s)\n", 
									cookie.Name, hoursLeft, expiresTime.Format("15:04"))
								validCookies++
								expiredSoon++
							} else { // меньше часа
								fmt.Printf("💥 %s: истекает ОЧЕНЬ СКОРО - через %.0f минут!\n", 
									cookie.Name, hoursLeft*60)
								expiredSoon++
							}
						} else {
							fmt.Printf("❌ %s: УЖЕ ИСТЕКЛА %s назад\n", 
								cookie.Name, time.Since(expiresTime).Round(time.Hour))
						}
					} else {
						fmt.Printf("⚡ %s: сессионная кука (до закрытия браузера)\n", cookie.Name)
						expiredSoon++
					}
				}
			}
		}
	}
	
	fmt.Println()
	fmt.Printf("📊 Результат: %d действительных куки, %d скоро истекут\n", validCookies, expiredSoon)
	
	if expiredSoon > validCookies/2 {
		fmt.Printf("🚨 ВНИМАНИЕ: Большинство куки скоро истекут!\n")
		fmt.Printf("💡 Рекомендуется обновить авторизацию с 'Stay signed in'\n")
	} else if validCookies > 0 {
		fmt.Printf("✅ Авторизация в норме\n")
	} else {
		fmt.Printf("❌ НЕТ действительных авторизационных куки!\n")
		fmt.Printf("🔄 Необходимо пересохранить состояние\n")
	}
	
	fmt.Println()
}

func main() {
	// Проверяем наличие файла storageState.json
	if _, err := os.Stat("storageState.json"); os.IsNotExist(err) {
		log.Fatalf("❌ Файл storageState.json не найден! Сначала запустите: go run ./cmd/chrome-export-state/main.go")
	}

	// Проверяем срок действия авторизационных куки
	checkAuthCookiesExpiry()

	// Запуск Playwright
	pw, err := playwright.Run()
	if err != nil {
		log.Fatalf("Playwright старт не удался: %v", err)
	}
	defer pw.Stop()

	// Запуск Playwright Chromium (встроенный)
	browser, err := pw.Chromium.Launch(playwright.BrowserTypeLaunchOptions{
		Headless: playwright.Bool(false), // показать окно для визуальной проверки
	})
	if err != nil {
		log.Fatalf("Не удалось запустить Chromium: %v", err)
	}
	defer browser.Close()

	// Новый контекст с импортом сохранённого состояния
	context, err := browser.NewContext(playwright.BrowserNewContextOptions{
		StorageStatePath: playwright.String("storageState.json"),
		Locale:           playwright.String("en-US"),
	})
	if err != nil {
		log.Fatalf("Не удалось создать контекст с состоянием: %v", err)
	}

	// Открыть страницу AI Studio
	page, err := context.NewPage()
	if err != nil {
		log.Fatalf("Не удалось создать страницу: %v", err)
	}

	log.Println("🔍 Проверяю доступ к AI Studio с сохранённым состоянием...")
	_, err = page.Goto("https://aistudio.google.com")
	if err != nil {
		log.Fatalf("Ошибка навигации: %v", err)
	}

	// Ждем загрузки страницы
	time.Sleep(3 * time.Second)

	// Получаем информацию о странице
	title, _ := page.Title()
	url := page.URL()
	
	log.Printf("📄 Заголовок страницы: %s", title)
	log.Printf("🌐 Текущий URL: %s", url)

	// Переходим на страницу генерации изображений
	log.Println("🔄 Переходим на страницу генерации изображений...")
	_, err = page.Goto("https://aistudio.google.com/app/u/1/prompts/new_image")
	if err != nil {
		log.Printf("⚠️  Ошибка навигации на страницу генерации: %v", err)
	}

	time.Sleep(5 * time.Second) // даем время для загрузки приложения

	title, _ = page.Title()
	url = page.URL()
	
	log.Printf("📄 Заголовок страницы генерации: %s", title)
	log.Printf("🌐 URL страницы генерации: %s", url)

	// Проверяем наличие поля для промпта
	log.Println("🔍 Ищу поле для ввода промпта...")
	
	// Пытаемся найти textarea или input для промпта
	promptSelectors := []string{
		"textarea[aria-label*='prompt' i]",
		"textarea[placeholder*='prompt' i]", 
		"textarea[placeholder*='describe' i]",
		"textarea[placeholder*='image' i]",
		"textarea", // fallback - любой textarea
	}

	promptFound := false
	var promptSelector string

	for _, selector := range promptSelectors {
		if count, err := page.Locator(selector).Count(); err == nil && count > 0 {
			promptFound = true
			promptSelector = selector
			log.Printf("✅ Найдено поле для промпта: %s", selector)
			
			// Пытаемся получить placeholder
			if placeholder, err := page.Locator(selector).GetAttribute("placeholder"); err == nil && placeholder != "" {
				log.Printf("📝 Placeholder: '%s'", placeholder)
			}
			break
		}
	}

	// Проверяем наличие кнопки Run/Generate
	runFound := false
	runSelectors := []string{
		"button[aria-label*='run' i]",
		"button:has-text('Run')",
		"button:has-text('Generate')", 
		"button[type='submit']",
	}

	for _, selector := range runSelectors {
		if count, err := page.Locator(selector).Count(); err == nil && count > 0 {
			runFound = true
			log.Printf("✅ Найдена кнопка запуска: %s", selector)
			break
		}
	}

	// Итоговая оценка
	if promptFound && runFound {
		log.Println("🎉 ОТЛИЧНО! AI Studio полностью доступен для генерации изображений!")
		log.Println("✅ Состояние сессии Chromium работает корректно")
		log.Println("✅ Можно интегрировать в бота")
		
		// Опционально: попробуем ввести тестовый промпт
		log.Println("🧪 Выполняю тестовый ввод промпта...")
		if err := page.Locator(promptSelector).Fill("test prompt"); err == nil {
			log.Println("✅ Ввод в поле промпта работает")
		} else {
			log.Printf("⚠️  Ошибка ввода в поле: %v", err)
		}
		
	} else {
		log.Println("❌ ПРОБЛЕМА! AI Studio недоступен полностью")
		if !promptFound {
			log.Println("❌ Поле для промпта не найдено")
		}
		if !runFound {
			log.Println("❌ Кнопка запуска не найдена")
		}
		log.Println("🔄 Возможно, нужно пересохранить состояние сессии")
	}

	log.Println("")
	log.Println("🔍 Окно браузера останется открытым для визуальной проверки")
	log.Println("📝 Проверьте состояние вручную и нажмите Enter для завершения...")
	fmt.Scanln()
}