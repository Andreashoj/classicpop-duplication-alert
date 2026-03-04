package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"
)

const (
	baseURL = "https://radio-playlists.jfmedier.dk/playlist/json"
	station = "classic"
)

type Song struct {
	Artist string `json:"artist"`
	Title  string `json:"title"`
	Time   string `json:"time"`
}

type PlayedSong struct {
	Song
	Day string
}

type Config struct {
	NtfyTopic string
}

func configFromEnv() Config {
	return Config{
		NtfyTopic: "classicpop-checker",
	}
}

func sendNotification(cfg Config, title string, message string) error {
	req, err := http.NewRequest("POST", "https://ntfy.sh/"+cfg.NtfyTopic,
		strings.NewReader(message))
	if err != nil {
		return err
	}
	req.Header.Set("Title", "🚨 "+title)
	req.Header.Set("Priority", "urgent")
	req.Header.Set("Tags", "rotating_light,money_with_wings")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return fmt.Errorf("ntfy returned status %d", resp.StatusCode)
	}

	return nil
}

func fetchPlaylist(day string, hour int) ([]Song, error) {
	reqURL := fmt.Sprintf("%s?station=%s&day=%s&time=%02d", baseURL, station, day, hour)

	resp, err := http.Get(reqURL)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var songs []Song
	if err := json.NewDecoder(resp.Body).Decode(&songs); err != nil {
		return nil, err
	}

	return songs, nil
}

func isStationJingle(song Song) bool {
	return song.Title == "" ||
		strings.Contains(song.Artist, "Classic Pop") ||
		strings.Contains(song.Artist, "Classic FM") ||
		strings.Contains(song.Title, "Classic Pop") ||
		strings.Contains(song.Title, "Classic FM")
}

func check(seen map[string][]PlayedSong, alerted map[string]bool, cfg Config) {
	now := time.Now()
	currentDay := now.Weekday()
	currentHour := now.Hour()

	days := []string{"Monday", "Tuesday", "Wednesday", "Thursday", "Friday"}
	weekdays := map[string]time.Weekday{
		"Monday":    time.Monday,
		"Tuesday":   time.Tuesday,
		"Wednesday": time.Wednesday,
		"Thursday":  time.Thursday,
		"Friday":    time.Friday,
	}

	for _, day := range days {
		maxHour := 16
		if weekdays[day] == currentDay {
			maxHour = currentHour + 1
		}

		for hour := 8; hour < maxHour; hour++ {
			songs, err := fetchPlaylist(day, hour)
			if err != nil {
				fmt.Printf("Error fetching %s %02d:00 — %v\n", day, hour, err)
				continue
			}

			for _, song := range songs {
				if isStationJingle(song) {
					continue
				}

				key := fmt.Sprintf("%s - %s", song.Artist, song.Title)

				alreadyRecorded := false
				for _, p := range seen[key] {
					if p.Day == day && p.Time == song.Time {
						alreadyRecorded = true
						break
					}
				}

				if !alreadyRecorded {
					seen[key] = append(seen[key], PlayedSong{Song: song, Day: day})
				}
			}
		}

		if weekdays[day] == currentDay {
			break
		}
	}

	// check for same-day duplicates and alert once
	for song, plays := range seen {
		if len(plays) > 1 {
			fmt.Printf("DEBUG SEEN: '%s' x%d\n", song, len(plays))
			for _, p := range plays {
				fmt.Printf("  → %s kl. %s\n", p.Day, p.Time)
			}
		}

		byDay := make(map[string][]PlayedSong)
		for _, p := range plays {
			byDay[p.Day] = append(byDay[p.Day], p)
		}

		for day, dayPlays := range byDay {
			if len(dayPlays) > 1 {
				alertKey := fmt.Sprintf("%s|%s", song, day)
				if alerted[alertKey] {
					continue
				}

				alerted[alertKey] = true

				msg := fmt.Sprintf("Spillet %d gange på %s:\n", len(dayPlays), day)
				for _, p := range dayPlays {
					msg += fmt.Sprintf("→ kl. %s\n", p.Time)
				}
				msg += "\nRing 72114600 og vind 3.000 kr!"

				fmt.Printf("🚨 %s\n%s\n", song, msg)

				if err := sendNotification(cfg, song, msg); err != nil {
					fmt.Printf("❌ Ntfy fejl: %v\n", err)
				} else {
					fmt.Println("✅ Notifikation sendt!")
				}
			}
		}
	}

	fmt.Printf("✓ Tjekket kl. %s\n", now.Format("15:04:05"))
}

func main() {
	cfg := configFromEnv()

	if cfg.NtfyTopic == "" {
		fmt.Println("❌ Mangler NTFY_TOPIC env var")
		fmt.Println("   Eksempel: export NTFY_TOPIC=\"classicpop-checker-x7k29m\"")
		os.Exit(1)
	}

	fmt.Println("🎙️  Classic Pop duplikat-checker starter...")
	fmt.Printf("   Notifikationer sendes til ntfy.sh/%s\n", cfg.NtfyTopic)
	fmt.Println("   Tjekker hvert 5. sekund")

	fmt.Println("📡 Sender test notifikation...")
	if err := sendNotification(cfg, "Test", "✅ Classic Pop checker er startet og klar!"); err != nil {
		fmt.Printf("❌ Ntfy fejl: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("✅ Test notifikation sendt!")

	seen := make(map[string][]PlayedSong)
	alerted := make(map[string]bool)

	check(seen, alerted, cfg)

	ticker := time.NewTicker(5 * time.Second)
	for range ticker.C {
		check(seen, alerted, cfg)
	}
}
