package aistudio

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/playwright-community/playwright-go"
)

// ElementInfo содержит информацию об элементе (для совместимости)
type ElementInfo struct {
	Selector string `json:"selector"`
	Type     string `json:"type"`
	Visible  bool   `json:"visible"`
	Enabled  bool   `json:"enabled"`
	Purpose  string `json:"purpose"`
}

type PlaywrightClient struct {
	playwright *playwright.Playwright
	browser    playwright.Browser
}

type GenerateImageRequest struct {
	Prompt string
}

type GenerateImageResponse struct {
	ImageData []byte
	Error     error
}

type GenerationError struct {
	Message    string
	Screenshot []byte
}

func (e *GenerationError) Error() string {
	return e.Message
}

// NewPlaywrightClient создает новый клиент AI Studio на базе Playwright
func NewPlaywrightClient() (*PlaywrightClient, error) {
	// Проверяем наличие storageState.json
	if _, err := os.Stat("storageState.json"); os.IsNotExist(err) {
		return nil, fmt.Errorf("файл storageState.json не найден. Сначала запустите утилиту сохранения состояния")
	}
	log.Printf("Found storageState.json file, proceeding with Playwright initialization...")

	// Выводим диагностическую информацию
	log.Printf("Environment diagnostics:")
	log.Printf("PLAYWRIGHT_BROWSERS_PATH: %s", os.Getenv("PLAYWRIGHT_BROWSERS_PATH"))
	log.Printf("HOME: %s", os.Getenv("HOME"))
	log.Printf("USER: %s", os.Getenv("USER"))

	// Проверяем наличие директории браузеров
	browsersPath := os.Getenv("PLAYWRIGHT_BROWSERS_PATH")
	if browsersPath == "" {
		browsersPath = "/ms-playwright"
	}
	if stat, err := os.Stat(browsersPath); err != nil {
		log.Printf("Browser directory %s error: %v", browsersPath, err)
	} else {
		log.Printf("Browser directory %s exists, isDir: %t", browsersPath, stat.IsDir())

		// Проверяем содержимое директории браузеров
		if entries, err := os.ReadDir(browsersPath); err != nil {
			log.Printf("Cannot read browser directory contents: %v", err)
		} else {
			log.Printf("Browser directory contents (%d entries):", len(entries))
			for i, entry := range entries {
				if i < 10 { // показываем только первые 10 записей
					log.Printf("  - %s (isDir: %t)", entry.Name(), entry.IsDir())
				}
			}
			if len(entries) > 10 {
				log.Printf("  ... and %d more entries", len(entries)-10)
			}
		}
	}

	// Проверяем домашнюю директорию
	homeDir := os.Getenv("HOME")
	if homeDir != "" {
		if stat, err := os.Stat(homeDir); err != nil {
			log.Printf("Home directory %s error: %v", homeDir, err)
		} else {
			log.Printf("Home directory %s exists, isDir: %t", homeDir, stat.IsDir())
		}
	}

	// Запуск Playwright (используем дефолтный путь к драйверу)
	log.Printf("Attempting to initialize Playwright...")
	pw, err := playwright.Run()
	if err != nil {
		log.Printf("Playwright.Run() failed with error: %v", err)
		return nil, fmt.Errorf("не удалось запустить Playwright: %v", err)
	}
	log.Printf("Playwright initialized successfully!")

	// Запуск Chrome в headless режиме
	browser, err := pw.Chromium.Launch(playwright.BrowserTypeLaunchOptions{
		Headless: playwright.Bool(true), // headless режим для бота
	})
	if err != nil {
		pw.Stop()
		return nil, fmt.Errorf("не удалось запустить браузер: %v", err)
	}

	return &PlaywrightClient{
		playwright: pw,
		browser:    browser,
	}, nil
}

// Close закрывает браузер и Playwright
func (c *PlaywrightClient) Close() {
	if c.browser != nil {
		c.browser.Close()
	}
	if c.playwright != nil {
		c.playwright.Stop()
	}
}

// GenerateImage генерирует изображение через AI Studio с fallback по моделям
func (c *PlaywrightClient) GenerateImage(ctx context.Context, request *GenerateImageRequest) (*GenerateImageResponse, error) {
	// Создаем новый контекст с сохранённым состоянием авторизации
	context, err := c.browser.NewContext(playwright.BrowserNewContextOptions{
		StorageStatePath: playwright.String("storageState.json"),
		Locale:           playwright.String("en-US"),
	})
	if err != nil {
		return &GenerateImageResponse{
			Error: fmt.Errorf("не удалось создать контекст: %v", err),
		}, nil
	}
	defer context.Close()

	// Создаем новую страницу
	page, err := context.NewPage()
	if err != nil {
		return &GenerateImageResponse{
			Error: fmt.Errorf("не удалось создать страницу: %v", err),
		}, nil
	}

	log.Printf("Navigating to Gemini page...")

	// Переходим на страницу Gemini
	_, err = page.Goto("https://gemini.google.com/app")
	if err != nil {
		return &GenerateImageResponse{
			Error: fmt.Errorf("ошибка навигации: %v", err),
		}, nil
	}

	// Ждем загрузки страницы
	time.Sleep(8 * time.Second)

	// Делаем скриншот после загрузки страницы
	saveScreenshot(page, "after_goto")

	// Добавляем диагностику
	title, _ := page.Title()
	url := page.URL()
	log.Printf("Page title: %s", title)
	log.Printf("Page URL: %s", url)

	// Пробуем генерировать с Gemini
	log.Printf("Attempting image generation with Gemini...")

	result, err := c.tryGenerateWithModel(page, "Gemini", request.Prompt)
	if err != nil {
		log.Printf("Failed with Gemini: %v", err)
		return &GenerateImageResponse{
			Error: fmt.Errorf("генерация в Gemini не удалась: %v", err),
		}, nil
	}

	log.Printf("Successfully generated with Gemini")
	return result, nil
}

func isDevMode() bool {
	if os.Getenv("DEV") == "1" {
		return true
	}

	return false
}

func saveScreenshot(page playwright.Page, name string) {
	if !isDevMode() {
		return
	}

	ts := time.Now().Format("20060102_150405")
	file := fmt.Sprintf("logs/%s_%s.png", name, ts)
	if err := os.MkdirAll("logs", 0o755); err != nil {
		log.Printf("mkdir logs error: %v", err)
	}
	if buf, err := page.Screenshot(playwright.PageScreenshotOptions{
		FullPage: playwright.Bool(true),
	}); err == nil {
		if err := os.WriteFile(file, buf, 0o644); err == nil {
			log.Printf("Saved screenshot: %s", file)
		} else {
			log.Printf("write screenshot error: %v", err)
		}
	} else {
		log.Printf("page.Screenshot error: %v", err)
	}
}

func saveFailureScreenshot(page playwright.Page, name string) []byte {
	buf, err := page.Screenshot(playwright.PageScreenshotOptions{
		FullPage: playwright.Bool(true),
	})
	if err != nil {
		log.Printf("failure screenshot error: %v", err)
		return nil
	}

	// В DEV режиме также сохраняем на диск для отладки
	if isDevMode() {
		ts := time.Now().Format("20060102_150405")
		file := fmt.Sprintf("logs/failure_%s_%s.png", name, ts)
		if err := os.MkdirAll("logs", 0o755); err != nil {
			log.Printf("mkdir logs error: %v", err)
		} else {
			if err := os.WriteFile(file, buf, 0o644); err == nil {
				log.Printf("Saved failure screenshot: %s", file)
			}
		}
	}

	log.Printf("Created failure screenshot for admin notification: %s", name)
	return buf
}

// tryGenerateWithModel пытается сгенерировать изображение в Gemini с retry логикой
func (c *PlaywrightClient) tryGenerateWithModel(page playwright.Page, modelName, prompt string) (*GenerateImageResponse, error) {
	log.Printf("Trying generation with Gemini...")

	const maxRetries = 3 // 1 основная попытка + 2 retry
	var lastErr error

	for attempt := 1; attempt <= maxRetries; attempt++ {
		log.Printf("Generation attempt %d/%d", attempt, maxRetries)

		// Если это не первая попытка, очищаем поле ввода от предыдущего промпта
		if attempt > 1 {
			log.Printf("Clearing input field for retry...")
			c.clearInputField(page)
		}

		result, err := c.attemptGeneration(page, modelName, prompt, attempt)
		if err == nil && result != nil {
			return result, nil
		}

		lastErr = err
		log.Printf("Attempt %d failed: %v", attempt, err)

		if attempt < maxRetries {
			log.Printf("Retrying in 5 seconds...")
			time.Sleep(5 * time.Second)
		}
	}

	return &GenerateImageResponse{
		Error: fmt.Errorf("все %d попытки генерации не удались, последняя ошибка: %v", maxRetries, lastErr),
	}, nil
}

// attemptGeneration выполняет одну попытку генерации изображения
func (c *PlaywrightClient) attemptGeneration(page playwright.Page, _, prompt string, attempt int) (*GenerateImageResponse, error) {
	log.Printf("Starting generation attempt %d...", attempt)

	// НОВЫЙ ПОДХОД: Ищем кнопку-подсказку "Create Image" напрямую
	log.Printf("Looking for 'Create Image' suggestion pill button...")
	createImagePillSelectors := []string{
		"button:has-text('Create Image')",             // Обычная кнопка с текстом
		"button.card:has-text('Create Image')",        // Кнопка с классом card
		"div[role='button']:has-text('Create Image')", // Div как кнопка
		"button:has-text('Создать изображение')",      // Русский текст
		"[role='button']:has-text('Create Image')",    // Любой элемент с ролью кнопки
		"button:has(span:text('Create Image'))",       // Кнопка с span внутри
		".card:has-text('Create Image')",              // Элемент с классом card
		"[data-testid*='create']:has-text('Image')",   // По data-testid
	}

	var createImageButton playwright.Locator
	createImageFound := false

	for _, selector := range createImagePillSelectors {
		locator := page.Locator(selector)
		if count, err := locator.Count(); err == nil && count > 0 {
			createImageButton = locator.First()
			createImageFound = true
			log.Printf("Found 'Create Image' pill button with selector: %s", selector)
			break
		}
	}

	if createImageFound {
		// Проверяем, что кнопка видима и кликабельна
		if visible, err := createImageButton.IsVisible(); err != nil || !visible {
			log.Printf("'Create Image' pill button is not visible: %v", err)
		} else if enabled, err := createImageButton.IsEnabled(); err != nil || !enabled {
			log.Printf("'Create Image' pill button is not enabled: %v", err)
		} else {
			log.Printf("'Create Image' pill button is visible and enabled, attempting force click...")

			// Используем сразу force click, так как обычный клик таймаутится
			if err := createImageButton.Click(playwright.LocatorClickOptions{Force: playwright.Bool(true)}); err == nil {
				log.Printf("'Create Image' pill button clicked successfully")
				time.Sleep(1 * time.Second)
			} else {
				log.Printf("Force click failed: %v, trying fallback approaches...", err)
			}
		}
	}

	// FALLBACK: Если кнопка-подсказка не найдена, пробуем через меню Tools
	if !createImageFound {
		log.Printf("'Create Image' pill button not found. Trying to open Tools menu as fallback...")

		toolsSelectors := []string{
			"toolbox-drawer button:has-text('Tools')", // Более точный селектор
			"button:has-text('Tools')",
			"button[aria-label*='Tools']",
			"[role='button']:has-text('Tools')",
		}

		var toolsButton playwright.Locator
		toolsFound := false

		for _, selector := range toolsSelectors {
			locator := page.Locator(selector)
			if count, err := locator.Count(); err == nil && count > 0 {
				toolsButton = locator.First()
				toolsFound = true
				log.Printf("Found Tools button with selector: %s", selector)
				break
			}
		}

		if toolsFound {
			if err := toolsButton.Click(); err != nil {
				log.Printf("Warning: failed to click Tools button: %v", err)
			} else {
				log.Printf("Tools button clicked")
				time.Sleep(1 * time.Second) // Ждем загрузки меню
				saveScreenshot(page, "tools_menu_opened")

				// Теперь ищем Create Image в меню
				createImageInMenuSelectors := []string{
					"mat-action-list button:has-text('Create image')",
					"button:has-text('Create Image')",
					"[role='menuitem']:has-text('Create Image')",
					"button:has-text('Создать изображение')",
				}

				for _, selector := range createImageInMenuSelectors {
					locator := page.Locator(selector)
					if count, err := locator.Count(); err == nil && count > 0 {
						if err := locator.First().Click(); err == nil {
							log.Printf("Found and clicked Create Image in menu with selector: %s", selector)
							createImageFound = true
							time.Sleep(1 * time.Second)
							saveScreenshot(page, "create_image_from_menu_activated")
							break
						}
					}
				}
			}
		}

		// Если и Tools не сработал, пробуем совсем старые селекторы
		if !createImageFound {
			log.Printf("Tools menu approach failed, trying legacy selectors...")
			imageModeSelectors := []string{
				"button:has(mat-icon[fonticon='photo_prints'])",
				"button:has-text('Изображение')",
				"button:has-text('Image')",
			}

			for _, selector := range imageModeSelectors {
				locator := page.Locator(selector)
				if count, err := locator.Count(); err == nil && count > 0 {
					if err := locator.First().Click(); err == nil {
						log.Printf("Found and clicked legacy image mode button with selector: %s", selector)
						time.Sleep(500 * time.Millisecond)
						saveScreenshot(page, "legacy_image_mode_activated")
						break
					}
				}
			}
		}
	}

	// Ищем поле для ввода промпта (новые селекторы для Gemini)
	promptSelectors := []string{
		"[role='textbox'][aria-label*='prompt' i]",
		"[role='textbox'][aria-label*='Введите' i]",
		"rich-textarea .ql-editor",
		"div[data-placeholder*='ask' i]",
		"div[contenteditable='true'][role='textbox']",
		".ql-editor",
	}

	var promptLocator playwright.Locator
	promptFound := false

	for _, selector := range promptSelectors {
		locator := page.Locator(selector)
		if count, err := locator.Count(); err == nil && count > 0 {
			promptLocator = locator.First()
			promptFound = true
			log.Printf("Found prompt field with selector: %s", selector)
			break
		}
	}

	if !promptFound {
		return nil, fmt.Errorf("поле для ввода промпта не найдено")
	}

	// Очищаем и заполняем промпт
	if err := promptLocator.Clear(); err != nil {
		log.Printf("Warning: failed to clear prompt field: %v", err)
	}
	if err := promptLocator.Fill(prompt); err != nil {
		return nil, fmt.Errorf("ошибка ввода промпта: %v", err)
	}

	// Ищем и нажимаем кнопку отправки (новые селекторы для Gemini)
	sendSelectors := []string{
		"button[aria-label*='Send' i]",
		"button[aria-label*='Отправить' i]",
		"button:has(mat-icon[fonticon='send'])",
		"button.send-button",
	}

	var sendButton playwright.Locator
	sendFound := false

	for _, selector := range sendSelectors {
		locator := page.Locator(selector)
		if count, err := locator.Count(); err == nil && count > 0 {
			if disabled, err := locator.IsDisabled(); err == nil && !disabled {
				sendButton = locator.First()
				sendFound = true
				log.Printf("Found active send button with selector: %s", selector)
				break
			}
		}
	}

	if !sendFound {
		return nil, fmt.Errorf("активная кнопка отправки не найдена")
	}

	// Нажимаем кнопку отправки
	if err := sendButton.Click(); err != nil {
		return nil, fmt.Errorf("ошибка нажатия кнопки отправки: %v", err)
	}

	saveScreenshot(page, "after_send_prompt")

	// Ждем появления изображения с постоянными скриншотами
	timeout := 90 * time.Second // Увеличиваем таймаут для генерации
	start := time.Now()
	screenshotCounter := 0

	for time.Since(start) < timeout {
		screenshotCounter++

		// Логируем прогресс каждые 10 секунд
		if screenshotCounter%20 == 0 { // каждые 10 секунд (0.5s * 20 = 10s)
			log.Printf("Generation in progress... elapsed: %.1fs", time.Since(start).Seconds())
		}

		// Проверяем на текстовые ответы (ошибки от Gemini)
		textResponseSelectors := []string{
			".model-response-text",
			".markdown",
			"[data-message-author-role='model'] .markdown",
			".response-container .text",
		}

		for _, textSelector := range textResponseSelectors {
			textLoc := page.Locator(textSelector)
			if count, err := textLoc.Count(); err == nil && count > 0 {
				if visible, err := textLoc.First().IsVisible(); err == nil && visible {
					textContent, _ := textLoc.First().TextContent()
					if textContent != "" {
						log.Printf("Found text response: %s", textContent)

						// Проверяем, это ошибка от сервиса или обычный текст
						lowerText := strings.ToLower(textContent)
						if strings.Contains(lowerText, "getting a lot of requests") ||
							strings.Contains(lowerText, "try again later") ||
							strings.Contains(lowerText, "couldn't do that") ||
							strings.Contains(lowerText, "не могу") ||
							strings.Contains(lowerText, "попробуйте позже") ||
							strings.Contains(lowerText, "слишком много запросов") {
							return nil, fmt.Errorf("получен текстовый ответ вместо изображения: %s", textContent)
						}
					}
				}
			}
		}

		// Ищем сгенерированное изображение
		imgSelectors := []string{
			"generated-image .image-container img",
			"single-image img.image",
			"img.image.loaded",
		}

		for _, imgSelector := range imgSelectors {
			imgLoc := page.Locator(imgSelector)
			if count, err := imgLoc.Count(); err == nil && count > 0 {
				if visible, err := imgLoc.First().IsVisible(); err == nil && visible {
					// Проверяем что это не blob URL - полностью игнорируем такие изображения
					imgSrc, _ := imgLoc.First().GetAttribute("src")
					if strings.HasPrefix(imgSrc, "blob:") {
						log.Printf("Ignoring blob URL image: %s", imgSrc)
						continue // Пропускаем blob URL изображения
					}

					log.Printf("Image found after %.1fs with selector: %s", time.Since(start).Seconds(), imgSelector)

					// Пытаемся скачать изображение через кнопку
					return c.downloadImageFromGemini(page)
				}
			}
		}

		time.Sleep(500 * time.Millisecond)
	}

	// Сохраняем скриншот ошибки для отправки админу
	failureScreenshot := saveFailureScreenshot(page, fmt.Sprintf("generation_timeout_attempt_%d", attempt))

	err := fmt.Errorf("таймаут ожидания генерации изображения")

	// Всегда возвращаем GenerationError с скриншотом при ошибках
	if failureScreenshot != nil && len(failureScreenshot) > 0 {
		return nil, &GenerationError{
			Message:    err.Error(),
			Screenshot: failureScreenshot,
		}
	}

	return nil, err
}

// downloadImageFromGemini скачивает изображение по URL из src атрибута
func (c *PlaywrightClient) downloadImageFromGemini(page playwright.Page) (*GenerateImageResponse, error) {
	log.Printf("Attempting to extract image URL from Gemini...")

	// Ищем тег img с сгенерированным изображением
	imgSelectors := []string{
		"img.image.animate.loaded",
		"img[alt*='Obraz' i]",
		"img[alt*='Image' i]",
		"img[src*='googleusercontent.com']",
		"img[autocrossorigin]",
	}

	var imgElement playwright.Locator
	imgFound := false

	for _, selector := range imgSelectors {
		locator := page.Locator(selector)
		if count, err := locator.Count(); err == nil && count > 0 {
			if visible, err := locator.First().IsVisible(); err == nil && visible {
				imgElement = locator.First()
				imgFound = true
				log.Printf("Found image element with selector: %s", selector)
				break
			}
		}
	}

	if !imgFound {
		failureScreenshot := saveFailureScreenshot(page, "image_element_not_found")
		if failureScreenshot != nil && len(failureScreenshot) > 0 {
			return nil, &GenerationError{
				Message:    "элемент изображения не найден",
				Screenshot: failureScreenshot,
			}
		}
		return nil, fmt.Errorf("элемент изображения не найден")
	}

	// Получаем src атрибут
	imageSrc, err := imgElement.GetAttribute("src")
	if err != nil || imageSrc == "" {
		failureScreenshot := saveFailureScreenshot(page, "image_src_empty")
		if failureScreenshot != nil && len(failureScreenshot) > 0 {
			return nil, &GenerationError{
				Message:    fmt.Sprintf("не удалось получить src изображения: %v", err),
				Screenshot: failureScreenshot,
			}
		}
		return nil, fmt.Errorf("не удалось получить src изображения: %v", err)
	}

	log.Printf("Found image URL: %s", imageSrc)

	// Проверяем что это не blob URL - Playwright не может скачать blob: протокол
	if strings.HasPrefix(imageSrc, "blob:") {
		log.Printf("Skipping blob URL, waiting for HTTP URL: %s", imageSrc)
		return nil, fmt.Errorf("blob URL не поддерживается, ожидаем HTTP URL")
	}

	// Добавляем =s1024 для получения изображения в большем размере
	downloadURL := imageSrc
	if strings.Contains(imageSrc, "googleusercontent.com") {
		if strings.Contains(imageSrc, "=s") {
			// Заменяем существующий параметр размера
			parts := strings.Split(imageSrc, "=s")
			if len(parts) > 1 {
				downloadURL = parts[0] + "=s1024"
			}
		} else {
			// Добавляем параметр размера
			downloadURL = imageSrc + "=s1024"
		}
	}

	log.Printf("Download URL: %s", downloadURL)

	// Для обычных URL используем стандартный метод
	response, err := page.Request().Get(downloadURL)
	if err != nil {
		return nil, fmt.Errorf("ошибка Playwright запроса: %v", err)
	}

	if response.Status() != 200 {
		return nil, fmt.Errorf("HTTP ошибка: %d %s", response.Status(), response.StatusText())
	}

	// Читаем данные изображения
	imageData, err := response.Body()
	if err != nil {
		return nil, fmt.Errorf("ошибка чтения данных изображения: %v", err)
	}

	log.Printf("Image successfully downloaded via Playwright, size: %d bytes", len(imageData))

	return &GenerateImageResponse{
		ImageData: imageData,
		Error:     nil,
	}, nil
}

// clearInputField очищает поле ввода промпта для повторной попытки
func (c *PlaywrightClient) clearInputField(page playwright.Page) {
	promptSelectors := []string{
		"[role='textbox'][aria-label*='prompt' i]",
		"[role='textbox'][aria-label*='Введите' i]",
		"rich-textarea .ql-editor",
		"div[data-placeholder*='ask' i]",
		"div[contenteditable='true'][role='textbox']",
		".ql-editor",
	}

	for _, selector := range promptSelectors {
		locator := page.Locator(selector)
		if count, err := locator.Count(); err == nil && count > 0 {
			if err := locator.First().Clear(); err == nil {
				log.Printf("Cleared input field with selector: %s", selector)
				return
			}
		}
	}

	log.Printf("Warning: could not find input field to clear")
}

// checkAndRefreshAuth проверяет срок действия куки и обновляет их при необходимости
func (c *PlaywrightClient) checkAndRefreshAuth() error {
	// Читаем текущее состояние
	data, err := os.ReadFile("storageState.json")
	if err != nil {
		return fmt.Errorf("failed to read storageState.json: %v", err)
	}

	var state struct {
		Cookies []struct {
			Name    string  `json:"name"`
			Domain  string  `json:"domain"`
			Expires float64 `json:"expires"`
		} `json:"cookies"`
	}

	if err := json.Unmarshal(data, &state); err != nil {
		return fmt.Errorf("failed to parse storageState.json: %v", err)
	}

	// Проверяем срок действия основных куки Google
	now := time.Now().Unix()
	hasValidAuth := false

	for _, cookie := range state.Cookies {
		if strings.Contains(cookie.Domain, "google.com") &&
			(cookie.Name == "SID" || cookie.Name == "HSID" || cookie.Name == "__Secure-1PSID" || cookie.Name == "SAPISID") {
			if cookie.Expires > float64(now)+3600 { // Проверяем что куки действительны еще минимум час
				hasValidAuth = true
				break
			}
		}
	}

	if !hasValidAuth {
		log.Printf("Auth cookies are expired or expiring soon, manual refresh needed")
		return fmt.Errorf("auth cookies expired")
	}

	log.Printf("Auth cookies are still valid")
	return nil
}

// EditImageFree редактирует изображение через Gemini с бананом
func (c *PlaywrightClient) EditImageFree(ctx context.Context, image []byte, secondImage []byte, prompt string) ([]byte, error) {
	log.Printf("Starting EditImageFree with prompt: %s", prompt)

	// Создаем новый контекст с сохранённым состоянием авторизации
	context, err := c.browser.NewContext(playwright.BrowserNewContextOptions{
		StorageStatePath: playwright.String("storageState.json"),
		Locale:           playwright.String("en-US"),
	})
	if err != nil {
		return nil, fmt.Errorf("не удалось создать контекст: %v", err)
	}
	defer context.Close()

	// Создаем новую страницу
	page, err := context.NewPage()
	if err != nil {
		return nil, fmt.Errorf("не удалось создать страницу: %v", err)
	}

	log.Printf("Navigating to Gemini page...")

	// Переходим на страницу Gemini
	_, err = page.Goto("https://gemini.google.com/app")
	if err != nil {
		failureScreenshot := saveFailureScreenshot(page, "navigation_failed")
		if failureScreenshot != nil && len(failureScreenshot) > 0 {
			return nil, &GenerationError{
				Message:    fmt.Sprintf("ошибка навигации: %v", err),
				Screenshot: failureScreenshot,
			}
		}
		return nil, fmt.Errorf("ошибка навигации: %v", err)
	}

	// Ждем загрузки страницы
	time.Sleep(8 * time.Second)

	// Ищем и кликаем кнопку банана (🍌 Obraz)
	bananaSelectors := []string{
		"button:has-text('🍌')",
		"button:has-text('Obraz')",
		"button:has(div:text('🍌'))",
		".toolbox-drawer-item-button:has-text('Obraz')",
		"button:has(div:has-text('🍌'))",
		"[aria-label*='Obraz']",
	}

	bananaButtonSelector := findFirstWorkingSelector(page, bananaSelectors)
	if bananaButtonSelector == "" {
		failureScreenshot := saveFailureScreenshot(page, "banana_button_not_found")
		if failureScreenshot != nil && len(failureScreenshot) > 0 {
			return nil, &GenerationError{
				Message:    "кнопка банана (🍌 Obraz) не найдена",
				Screenshot: failureScreenshot,
			}
		}
		return nil, fmt.Errorf("кнопка банана (🍌 Obraz) не найдена")
	}

	log.Printf("Found banana button with selector: %s", bananaButtonSelector)

	// Кликаем кнопку банана
	bananaButton := page.Locator(bananaButtonSelector)
	if err := bananaButton.Click(); err != nil {
		failureScreenshot := saveFailureScreenshot(page, "banana_button_click_failed")
		if failureScreenshot != nil && len(failureScreenshot) > 0 {
			return nil, &GenerationError{
				Message:    fmt.Sprintf("ошибка клика по кнопке банана: %v", err),
				Screenshot: failureScreenshot,
			}
		}
		return nil, fmt.Errorf("ошибка клика по кнопке банана: %v", err)
	}

	log.Printf("Successfully clicked banana button")

	// Ждем появления интерфейса загрузки изображений
	time.Sleep(3 * time.Second)

	// Ищем кнопку загрузки изображений после клика по банану
	uploadSelectors := []string{
		"button:has(mat-icon[fonticon='add_2'])",              // Самый надежный по нашим тестам
		".upload-button button",                               // Через родительский контейнер
		"mat-icon[fonticon='add_2']",                          // Сама иконка
		".file-uploader button",                               // В file-uploader
		".uploader-button-container button",                   // В контейнере
		"button[aria-label*='upload' i]",                      // По aria-label
		"button[aria-label*='Add file' i]",                    // Альтернативный aria-label
		".upload-button",                                      // Основной класс
		"button.mat-mdc-icon-button",                          // Material icon button
		"button[aria-label*='Otwórz menu przesyłania pliku']", // Польский вариант
	}

	uploadButtonSelector := findFirstWorkingSelector(page, uploadSelectors)
	if uploadButtonSelector == "" {
		failureScreenshot := saveFailureScreenshot(page, "upload_button_not_found")
		if failureScreenshot != nil && len(failureScreenshot) > 0 {
			return nil, &GenerationError{
				Message:    "кнопка загрузки изображений не найдена",
				Screenshot: failureScreenshot,
			}
		}
		return nil, fmt.Errorf("кнопка загрузки изображений не найдена")
	}

	log.Printf("Found upload button with selector: %s", uploadButtonSelector)

	// Кликаем кнопку с + чтобы открыть меню загрузки
	uploadButton := page.Locator(uploadButtonSelector)

	// Проверяем что элемент видим и кликабелен
	isVisible, err := uploadButton.IsVisible()
	if err != nil {
		log.Printf("Error checking upload button visibility: %v", err)
	} else if !isVisible {
		log.Printf("Upload button is not visible (selector: %s), trying to wait...", uploadButtonSelector)
		// Ждем появления элемента с таймаутом
		err = uploadButton.WaitFor(playwright.LocatorWaitForOptions{
			State:   playwright.WaitForSelectorStateVisible,
			Timeout: playwright.Float(10000),
		})
		if err != nil {
			log.Printf("Upload button did not become visible: %v", err)
			// Пробуем найти альтернативные селекторы
			log.Printf("Trying alternative selectors...")
			alternativeSelectors := []string{
				"button:has(mat-icon[fonticon='add_2'])",
				".upload-button button",
				"mat-icon[fonticon='add_2']",
			}

			for _, altSel := range alternativeSelectors {
				altLocator := page.Locator(altSel)
				if altCount, altErr := altLocator.Count(); altErr == nil && altCount > 0 {
					if altVisible, altErr := altLocator.First().IsVisible(); altErr == nil && altVisible {
						log.Printf("Found alternative upload button with selector: %s", altSel)
						uploadButton = altLocator.First()
						uploadButtonSelector = altSel
						isVisible = true
						break
					}
				}
			}
		} else {
			log.Printf("Upload button became visible after waiting")
		}
	} else {
		log.Printf("Upload button is visible")
	}

	// Проверяем что элемент isEnabled
	isEnabled, err := uploadButton.IsEnabled()
	if err != nil {
		log.Printf("Error checking upload button enabled state: %v", err)
	} else if !isEnabled {
		log.Printf("Upload button is not enabled")
	}

	log.Printf("Attempting to click upload button...")

	// Пробуем обычный клик
	var clickErr error
	clickErr = uploadButton.Click()
	if clickErr != nil {
		log.Printf("Regular click failed with error: %v", clickErr)

		// Пробуем ForceClick как fallback
		log.Printf("Trying force click...")
		clickErr = uploadButton.Click(playwright.LocatorClickOptions{
			Force: playwright.Bool(true),
		})

		if clickErr != nil {
			log.Printf("Force click also failed: %v", clickErr)

			// Пробуем JavaScript клик как последний resort
			log.Printf("Trying JavaScript click...")
			// Экранируем селектор для безопасного использования в JavaScript
			escapedSelector := strings.ReplaceAll(uploadButtonSelector, "'", "\\'")
			jsClickScript := `
				const selector = '` + escapedSelector + `';
				const element = document.querySelector(selector);
				if (element) {
					element.click();
					return true;
				}
				return false;
			`

			jsResult, jsErr := page.Evaluate(jsClickScript)
			if jsErr != nil || jsResult != true {
				log.Printf("JavaScript click failed: %v", jsErr)
				failureScreenshot := saveFailureScreenshot(page, "upload_button_click_failed")
				if failureScreenshot != nil && len(failureScreenshot) > 0 {
					return nil, &GenerationError{
						Message:    fmt.Sprintf("ошибка клика по кнопке загрузки: %v", clickErr),
						Screenshot: failureScreenshot,
					}
				}
				return nil, fmt.Errorf("ошибка клика по кнопке загрузки: %v", clickErr)
			}
			log.Printf("JavaScript click succeeded")
		} else {
			log.Printf("Force click succeeded")
		}
	} else {
		log.Printf("Regular click succeeded")
	}

	log.Printf("Successfully clicked upload button, waiting for menu...")

	// Ждем появления меню с опциями загрузки
	time.Sleep(2 * time.Second)

	// Теперь ищем опцию загрузки изображений в открывшемся меню
	imageUploadOptionSelectors := []string{
		"button[aria-label*='Prześlij pliki']",
		"button:has-text('Prześlij pliki')",
		"button:has-text('Upload')",
		".file-uploader button:has-text('Prześlij')",
		"[data-test-id='local-images-files-uploader-button']",
	}

	var imageUploadOption playwright.Locator
	uploadOptionFound := false

	for _, selector := range imageUploadOptionSelectors {
		locator := page.Locator(selector)
		if count, err := locator.Count(); err == nil && count > 0 {
			if visible, err := locator.First().IsVisible(); err == nil && visible {
				imageUploadOption = locator.First()
				uploadOptionFound = true
				log.Printf("Found image upload option with selector: %s", selector)
				break
			}
		}
	}

	if !uploadOptionFound {
		failureScreenshot := saveFailureScreenshot(page, "upload_option_not_found")
		if failureScreenshot != nil && len(failureScreenshot) > 0 {
			return nil, &GenerationError{
				Message:    "опция загрузки изображений не найдена в меню",
				Screenshot: failureScreenshot,
			}
		}
		return nil, fmt.Errorf("опция загрузки изображений не найдена в меню")
	}

	// Кликаем опцию загрузки изображений
	if err := imageUploadOption.Click(); err != nil {
		failureScreenshot := saveFailureScreenshot(page, "upload_option_click_failed")
		if failureScreenshot != nil && len(failureScreenshot) > 0 {
			return nil, &GenerationError{
				Message:    fmt.Sprintf("ошибка клика по опции загрузки: %v", err),
				Screenshot: failureScreenshot,
			}
		}
		return nil, fmt.Errorf("ошибка клика по опции загрузки: %v", err)
	}

	log.Printf("Successfully clicked image upload option")

	// Создаем временные файлы для изображений
	tempFiles := make([]string, 0)
	defer func() {
		// Очищаем временные файлы
		for _, file := range tempFiles {
			os.Remove(file)
		}
	}()

	// Сохраняем первое изображение во временный файл
	primaryImagePath, err := saveImageToTempFile(image, "primary_image")
	if err != nil {
		return nil, fmt.Errorf("ошибка сохранения изображения: %v", err)
	}
	tempFiles = append(tempFiles, primaryImagePath)

	// Если есть второе изображение, сохраняем его тоже
	var secondaryImagePath string
	if len(secondImage) > 0 {
		secondaryImagePath, err = saveImageToTempFile(secondImage, "secondary_image")
		if err != nil {
			return nil, fmt.Errorf("ошибка сохранения второго изображения: %v", err)
		}
		tempFiles = append(tempFiles, secondaryImagePath)
	}

	// Находим input[type="file"] и загружаем изображения
	fileInput := page.Locator("input[type='file']")

	if len(secondImage) > 0 {
		// Загружаем два изображения
		uploadFiles := []string{primaryImagePath, secondaryImagePath}
		if err := fileInput.SetInputFiles(uploadFiles); err != nil {
			failureScreenshot := saveFailureScreenshot(page, "file_upload_failed")
			if failureScreenshot != nil && len(failureScreenshot) > 0 {
				return nil, &GenerationError{
					Message:    fmt.Sprintf("ошибка загрузки файлов: %v", err),
					Screenshot: failureScreenshot,
				}
			}
			return nil, fmt.Errorf("ошибка загрузки файлов: %v", err)
		}
		log.Printf("Successfully uploaded two images")
	} else {
		// Загружаем одно изображение
		if err := fileInput.SetInputFiles(primaryImagePath); err != nil {
			failureScreenshot := saveFailureScreenshot(page, "file_upload_failed")
			if failureScreenshot != nil && len(failureScreenshot) > 0 {
				return nil, &GenerationError{
					Message:    fmt.Sprintf("ошибка загрузки файла: %v", err),
					Screenshot: failureScreenshot,
				}
			}
			return nil, fmt.Errorf("ошибка загрузки файла: %v", err)
		}
		log.Printf("Successfully uploaded image")
	}

	// Ждем загрузки изображений
	time.Sleep(5 * time.Second)

	// Вводим промпт
	promptSelectors := []string{
		"[role='textbox'][aria-label*='prompt' i]",
		"[role='textbox'][aria-label*='Введите' i]",
		"rich-textarea .ql-editor",
		"div[data-placeholder*='ask' i]",
		"div[contenteditable='true'][role='textbox']",
		".ql-editor",
	}

	var promptInput playwright.Locator
	promptFound := false

	for _, selector := range promptSelectors {
		locator := page.Locator(selector)
		if count, err := locator.Count(); err == nil && count > 0 {
			if visible, err := locator.First().IsVisible(); err == nil && visible {
				promptInput = locator.First()
				promptFound = true
				log.Printf("Found prompt input with selector: %s", selector)
				break
			}
		}
	}

	if !promptFound {
		failureScreenshot := saveFailureScreenshot(page, "prompt_input_not_found")
		if failureScreenshot != nil && len(failureScreenshot) > 0 {
			return nil, &GenerationError{
				Message:    "поле ввода промпта не найдено",
				Screenshot: failureScreenshot,
			}
		}
		return nil, fmt.Errorf("поле ввода промпта не найдено")
	}

	// Вводим промпт
	if err := promptInput.Fill(prompt); err != nil {
		failureScreenshot := saveFailureScreenshot(page, "prompt_input_failed")
		if failureScreenshot != nil && len(failureScreenshot) > 0 {
			return nil, &GenerationError{
				Message:    fmt.Sprintf("ошибка ввода промпта: %v", err),
				Screenshot: failureScreenshot,
			}
		}
		return nil, fmt.Errorf("ошибка ввода промпта: %v", err)
	}

	log.Printf("Successfully entered prompt: %s", prompt)

	// Ждем немного перед отправкой
	time.Sleep(2 * time.Second)

	// Ищем и кликаем кнопку отправки
	sendButtonSelectors := []string{
		"button[aria-label*='Send' i]",
		"button[aria-label*='Отправить' i]",
		"button:has(mat-icon[fonticon='send'])",
		"button.send-button",
		"button[aria-label*='Generate' i]",
	}

	var sendButton playwright.Locator
	sendFound := false

	for _, selector := range sendButtonSelectors {
		locator := page.Locator(selector)
		if count, err := locator.Count(); err == nil && count > 0 {
			if visible, err := locator.First().IsVisible(); err == nil && visible {
				sendButton = locator.First()
				sendFound = true
				log.Printf("Found send button with selector: %s", selector)
				break
			}
		}
	}

	if !sendFound {
		failureScreenshot := saveFailureScreenshot(page, "send_button_not_found")
		if failureScreenshot != nil && len(failureScreenshot) > 0 {
			return nil, &GenerationError{
				Message:    "кнопка отправки не найдена",
				Screenshot: failureScreenshot,
			}
		}
		return nil, fmt.Errorf("кнопка отправки не найдена")
	}

	// Кликаем кнопку отправки
	if err := sendButton.Click(); err != nil {
		failureScreenshot := saveFailureScreenshot(page, "send_button_click_failed")
		if failureScreenshot != nil && len(failureScreenshot) > 0 {
			return nil, &GenerationError{
				Message:    fmt.Sprintf("ошибка клика по кнопке отправки: %v", err),
				Screenshot: failureScreenshot,
			}
		}
		return nil, fmt.Errorf("ошибка клика по кнопке отправки: %v", err)
	}

	saveScreenshot(page, "after_send_prompt")

	// Ждем появления изображения с постоянными скриншотами (точно как в gen_slop)
	timeout := 90 * time.Second // Увеличиваем таймаут для генерации
	start := time.Now()
	screenshotCounter := 0

	for time.Since(start) < timeout {
		screenshotCounter++

		// Логируем прогресс каждые 10 секунд
		if screenshotCounter%20 == 0 { // каждые 10 секунд (0.5s * 20 = 10s)
			log.Printf("Generation in progress... elapsed: %.1fs", time.Since(start).Seconds())
		}

		// Проверяем на текстовые ответы (ошибки от Gemini) - как в gen_slop
		textResponseSelectors := []string{
			".model-response-text",
			".markdown",
			"[data-message-author-role='model'] .markdown",
			".response-container .text",
		}

		for _, textSelector := range textResponseSelectors {
			textLoc := page.Locator(textSelector)
			if count, err := textLoc.Count(); err == nil && count > 0 {
				if visible, err := textLoc.First().IsVisible(); err == nil && visible {
					textContent, _ := textLoc.First().TextContent()
					if textContent != "" {
						log.Printf("Found text response: %s", textContent)

						// Проверяем, это ошибка от сервиса или обычный текст (те же проверки что в gen_slop)
						lowerText := strings.ToLower(textContent)
						if strings.Contains(lowerText, "getting a lot of requests") ||
							strings.Contains(lowerText, "try again later") ||
							strings.Contains(lowerText, "couldn't do that") ||
							strings.Contains(lowerText, "не могу") ||
							strings.Contains(lowerText, "попробуйте позже") ||
							strings.Contains(lowerText, "слишком много запросов") {
							return nil, fmt.Errorf("получен текстовый ответ вместо изображения: %s", textContent)
						}
					}
				}
			}
		}

		// Ищем сгенерированное изображение (те же селекторы что в gen_slop)
		imgSelectors := []string{
			"generated-image .image-container img",
			"single-image img.image",
			"img.image.loaded",
			"img.image.animate.loaded",
			"img[alt*='Obraz' i]",
			"img[alt*='Image' i]",
			"img[src*='googleusercontent.com']",
			"img[autocrossorigin]",
		}

		for _, imgSelector := range imgSelectors {
			imgLoc := page.Locator(imgSelector)
			if count, err := imgLoc.Count(); err == nil && count > 0 {
				if visible, err := imgLoc.First().IsVisible(); err == nil && visible {
					// Проверяем что это новое сгенерированное изображение (с googleusercontent)
					imgSrc, _ := imgLoc.First().GetAttribute("src")
					if imgSrc == "" || !strings.Contains(imgSrc, "googleusercontent.com") {
						continue // Пропускаем старые изображения
					}

					// Проверяем что это не blob URL - полностью игнорируем такие изображения
					if strings.HasPrefix(imgSrc, "blob:") {
						log.Printf("Ignoring blob URL image: %s", imgSrc)
						continue // Пропускаем blob URL изображения
					}

					log.Printf("Image found after %.1fs with selector: %s", time.Since(start).Seconds(), imgSelector)

					// Пытаемся скачать изображение через кнопку (тот же метод что в gen_slop)
					response, err := c.downloadImageFromGemini(page)
					if err != nil {
						return nil, err
					}
					if response.Error != nil {
						return nil, response.Error
					}
					log.Printf("Successfully downloaded edited image, size: %d bytes", len(response.ImageData))
					return response.ImageData, nil
				}
			}
		}

		time.Sleep(500 * time.Millisecond) // Такая же пауза как в gen_slop
	}

	// Сохраняем скриншот ошибки для отправки админу
	failureScreenshot := saveFailureScreenshot(page, "generation_timeout")

	genErr := fmt.Errorf("таймаут ожидания генерации изображения")
	if failureScreenshot != nil && len(failureScreenshot) > 0 {
		return nil, &GenerationError{
			Message:    genErr.Error(),
			Screenshot: failureScreenshot,
		}
	}
	return nil, genErr
}

// saveImageToTempFile сохраняет изображение во временный файл
func saveImageToTempFile(imageData []byte, prefix string) (string, error) {
	// Создаем временный файл
	tempFile, err := os.CreateTemp("", prefix+"_*.jpg")
	if err != nil {
		return "", fmt.Errorf("ошибка создания временного файла: %v", err)
	}
	defer tempFile.Close()

	// Записываем данные изображения
	if _, err := tempFile.Write(imageData); err != nil {
		os.Remove(tempFile.Name())
		return "", fmt.Errorf("ошибка записи во временный файл: %v", err)
	}

	return tempFile.Name(), nil
}

// findFirstWorkingSelector находит первый работающий селектор из списка
func findFirstWorkingSelector(page playwright.Page, selectors []string) string {
	for _, selector := range selectors {
		locator := page.Locator(selector)
		if count, err := locator.Count(); err == nil && count > 0 {
			if visible, err := locator.First().IsVisible(); err == nil && visible {
				return selector
			}
		}
	}
	return ""
}
