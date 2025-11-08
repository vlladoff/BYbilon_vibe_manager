// chrome-export-state.go - экспорт storageState.json из Chrome через CDP
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io/ioutil"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/mafredri/cdp"
	"github.com/mafredri/cdp/protocol/network"
	"github.com/mafredri/cdp/protocol/runtime"
	"github.com/mafredri/cdp/rpcc"
)

type PWCookie struct {
	Name     string  `json:"name"`
	Value    string  `json:"value"`
	Domain   string  `json:"domain"`
	Path     string  `json:"path"`
	Expires  float64 `json:"expires"` // seconds epoch
	HttpOnly bool    `json:"httpOnly"`
	Secure   bool    `json:"secure"`
	SameSite string  `json:"sameSite"` // "Lax"/"None"/"Strict"
}

type PWLocalStorageKV struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type PWOrigin struct {
	Origin       string             `json:"origin"`
	LocalStorage []PWLocalStorageKV `json:"localStorage"`
}

type PWStorageState struct {
	Cookies []PWCookie `json:"cookies"`
	Origins []PWOrigin `json:"origins"`
}

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

// analyzeAuthCookies анализирует срок действия авторизационных куки
func analyzeAuthCookies(cookies []PWCookie) {
	authCookies := []string{"SID", "HSID", "__Secure-1PSID", "__Secure-3PSID", "SAPISID", "__Secure-1PAPISID", "__Secure-3PAPISID"}

	fmt.Println("\n🍪 Анализ авторизационных куки:")
	now := time.Now().Unix()
	validCookies := 0
	shortLived := 0

	for _, cookie := range cookies {
		if strings.Contains(cookie.Domain, "google.com") {
			for _, authCookie := range authCookies {
				if cookie.Name == authCookie {
					if cookie.Expires > 0 {
						expiresTime := time.Unix(int64(cookie.Expires), 0)
						hoursLeft := time.Until(expiresTime).Hours()

						if cookie.Expires > float64(now) {
							if hoursLeft > 24*7 { // больше недели
								fmt.Printf("✅ %s: действительна %.0f дней (%s)\n",
									cookie.Name, hoursLeft/24, expiresTime.Format("2006-01-02 15:04"))
								validCookies++
							} else if hoursLeft > 24 { // больше дня
								fmt.Printf("⚠️  %s: действительна %.1f дней (%s)\n",
									cookie.Name, hoursLeft/24, expiresTime.Format("2006-01-02 15:04"))
								validCookies++
								shortLived++
							} else { // меньше дня
								fmt.Printf("🚨 %s: истекает через %.1f часов (%s)\n",
									cookie.Name, hoursLeft, expiresTime.Format("2006-01-02 15:04"))
								validCookies++
								shortLived++
							}
						} else {
							fmt.Printf("❌ %s: УЖЕ ИСТЕКЛА\n", cookie.Name)
						}
					} else {
						fmt.Printf("⚡ %s: сессионная кука (до закрытия браузера)\n", cookie.Name)
						shortLived++
					}
				}
			}
		}
	}

	if shortLived > 0 {
		fmt.Printf("\n⚠️  Найдено %d кратковременных куки!\n", shortLived)
		fmt.Printf("💡 Совет: При входе в Google обязательно поставьте 'Stay signed in' / 'Оставаться в системе'\n")
	}

	if validCookies > 0 {
		fmt.Printf("\n✅ Всего действительных авторизационных куки: %d\n", validCookies)
	} else {
		fmt.Printf("\n❌ НЕ НАЙДЕНО действительных авторизационных куки!\n")
		fmt.Printf("🔄 Войдите в аккаунт Google заново и поставьте 'Stay signed in'\n")
	}
}

func main() {
	fmt.Println("🔍 Экспортирую состояние из Chrome через CDP...")

	// 1) browser-level ws
	resp, err := http.Get("http://127.0.0.1:9222/json/version")
	if err != nil {
		log.Fatalf("fetch /json/version failed: %v\nЗапустите Chrome с командой:\n\"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome\" --remote-debugging-port=9222 --user-data-dir=\"/Users/vlladoff/personal/projects/poopbot/chrome-profile\" --no-first-run --no-default-browser-check \"https://gemini.google.com/app\"", err)
	}
	defer resp.Body.Close()
	data, _ := ioutil.ReadAll(resp.Body)
	var ver map[string]interface{}
	_ = json.Unmarshal(data, &ver)
	browserWS, _ := ver["webSocketDebuggerUrl"].(string)
	if browserWS == "" {
		log.Fatal("webSocketDebuggerUrl empty; запустите Chrome с --remote-debugging-port=9222")
	}

	// 2) Ищем вкладку Gemini или AI Studio для получения cookies и localStorage
	fmt.Println("🔍 Ищу вкладку Gemini или AI Studio...")
	listResp, err := http.Get("http://127.0.0.1:9222/json/list")
	must(err)
	defer listResp.Body.Close()
	listData, _ := ioutil.ReadAll(listResp.Body)
	var pages []map[string]interface{}
	_ = json.Unmarshal(listData, &pages)

	var tabWS string
	var foundURL string
	for _, p := range pages {
		if url, _ := p["url"].(string); url != "" {
			// Ищем вкладку Gemini или AI Studio
			if strings.Contains(url, "gemini.google.com") || strings.Contains(url, "aistudio.google.com") {
				if ws, ok := p["webSocketDebuggerUrl"].(string); ok {
					tabWS = ws
					foundURL = url
					fmt.Printf("✅ Найдена вкладка: %s\n", url)
					break
				}
			}
		}
	}
	if tabWS == "" {
		fmt.Println("⚠️  Не нашли вкладку Gemini или AI Studio. Откройте https://gemini.google.com/app или https://aistudio.google.com в том Chrome и повторите.")
		log.Fatal("Нужна открытая вкладка Gemini или AI Studio")
	}

	// 3) Подключаемся к page target для получения cookies и localStorage
	fmt.Println("📱 Получаю cookies и localStorage...")
	tabConn, err := rpcc.DialContext(context.Background(), tabWS)
	must(err)
	defer tabConn.Close()
	tab := cdp.NewClient(tabConn)

	// Включаем Network домен (только для page targets!)
	err = tab.Network.Enable(context.Background(), network.NewEnableArgs())
	must(err)

	// Получаем cookies через Network.GetAllCookies
	cookiesRes, err := tab.Network.GetAllCookies(context.Background())
	must(err)

	var cookies []PWCookie
	for _, c := range cookiesRes.Cookies {
		sameSite := "Lax"
		switch c.SameSite {
		case network.CookieSameSiteNone:
			sameSite = "None"
		case network.CookieSameSiteStrict:
			sameSite = "Strict"
		default:
			sameSite = "Lax"
		}
		cookies = append(cookies, PWCookie{
			Name:     c.Name,
			Value:    c.Value,
			Domain:   c.Domain,
			Path:     c.Path,
			Expires:  c.Expires,
			HttpOnly: c.HTTPOnly,
			Secure:   c.Secure,
			SameSite: sameSite,
		})
	}

	// Выполним JS: достанем localStorage целиком
	eval, err := tab.Runtime.Evaluate(context.Background(), &runtime.EvaluateArgs{
		Expression:    "(() => { const out = []; for (let i=0;i<localStorage.length;i++){ const k=localStorage.key(i); out.push([k, localStorage.getItem(k)]);} return JSON.stringify(out) })()",
		ReturnByValue: &[]bool{true}[0],
	})
	must(err)
	var kvPairs [][]string
	if eval != nil && eval.Result.Type == "string" {
		var valueStr string
		_ = json.Unmarshal(eval.Result.Value, &valueStr)
		_ = json.Unmarshal([]byte(valueStr), &kvPairs)
	}
	var ls []PWLocalStorageKV
	for _, kv := range kvPairs {
		if len(kv) == 2 {
			ls = append(ls, PWLocalStorageKV{Name: kv[0], Value: kv[1]})
		}
	}

	var origins []PWOrigin
	// Определяем origin на основе найденной вкладки
	origin := "https://aistudio.google.com"
	if strings.Contains(foundURL, "gemini.google.com") {
		origin = "https://gemini.google.com"
	}

	origins = append(origins, PWOrigin{
		Origin:       origin,
		LocalStorage: ls,
	})
	fmt.Printf("✅ Получено %d cookies и %d localStorage записей для %s\n", len(cookies), len(ls), origin)

	// Анализируем срок действия авторизационных куки
	analyzeAuthCookies(cookies)

	// 4) Собираем storageState.json
	fmt.Println("💾 Сохраняю storageState.json...")
	state := PWStorageState{
		Cookies: cookies,
		Origins: origins,
	}
	out, _ := json.MarshalIndent(state, "", "  ")
	err = ioutil.WriteFile("storageState.json", out, 0644)
	must(err)
	fmt.Printf("✅ storageState.json успешно сохранён для %s (cookies + localStorage)!\n", origin)
	fmt.Println()
}
