package main

import (
	"crypto/subtle"
	"encoding/base64"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

var VERSION = ""
var GITREV = ""
var BUILDTIME = ""

var configFile = "config.yml"
var config Config

func parseFlags() {
	flag.Usage = func() {
		fmt.Printf("Usage: %s [-c configFile] [-h] [-v]\n", os.Args[0])
		flag.PrintDefaults()
		os.Exit(0)
	}
	var showHelp bool
	flag.BoolVar(&showHelp, "h", false, "Show this help")
	var showVersion bool
	flag.BoolVar(&showVersion, "v", false, "Show version information")
	flag.StringVar(&configFile, "c", "config.yml", "Path to config file")
	flag.Parse()
	if showHelp {
		flag.Usage()
	}
	if showVersion {
		fmt.Println("Version      : ", VERSION)
		fmt.Println("Git revision : ", GITREV)
		fmt.Println("Build date   : ", BUILDTIME)
		os.Exit(0)
	}
}

func main() {
	parseFlags()
	err := config.load(configFile)
	if err != nil {
		log.Fatalln(err)
	}
	gin.SetMode(gin.ReleaseMode)
	router := gin.Default()
	router.LoadHTMLGlob("templates/*.html")

	// Аутентификация подключается до регистрации маршрутов,
	// иначе она не действует на статику и favicon.
	if config.Auth.Username != "" && config.Auth.Password != "" {
		router.Use(authMiddleware())
	}

	router.Static("/images", "./images")
	router.StaticFile("/favicon.png", "./images/favicon.png")

	router.GET("/", mainPage)
	err = router.Run("0.0.0.0:" + config.Server.Port)
	if err != nil {
		log.Fatalln("Cant run server", err)
	}
}

type TemplateData struct {
	Users       []UserStat
	Summary     Summary
	GeneratedAt string
	Error       string
}

type Summary struct {
	Users           int
	Online          int
	Sessions        int
	LastConnectUser string
	LastConnectTime string
}

type UserStat struct {
	Name      string
	Initial   string
	HasActive bool
	Sessions  []SessionInterval
	TotalTime string
	LastSeen  string
}

type SessionInterval struct {
	IsActive       bool
	StartFormatted string
	EndFormatted   string
	Duration       string
	StartUnix      int64
	EndUnix        int64
	Remote         string
}

func sessionDuration(start, end time.Time) time.Duration {
	if end.IsZero() {
		end = time.Now()
	}
	duration := end.Sub(start)
	if duration < 0 {
		return 0
	}
	return duration
}

func formatDuration(start, end time.Time) string {
	duration := sessionDuration(start, end)

	hours := int(duration.Hours())
	minutes := int(duration.Minutes()) % 60
	seconds := int(duration.Seconds()) % 60

	if hours > 0 {
		return fmt.Sprintf("%dч %dм %dс", hours, minutes, seconds)
	} else if minutes > 0 {
		return fmt.Sprintf("%dм %dс", minutes, seconds)
	}
	return fmt.Sprintf("%dс", seconds)
}

func formatTotal(duration time.Duration) string {
	if duration <= 0 {
		return "0м"
	}
	days := int(duration.Hours()) / 24
	hours := int(duration.Hours()) % 24
	minutes := int(duration.Minutes()) % 60

	switch {
	case days > 0:
		return fmt.Sprintf("%dд %dч %dм", days, hours, minutes)
	case hours > 0:
		return fmt.Sprintf("%dч %dм", hours, minutes)
	case minutes > 0:
		return fmt.Sprintf("%dм", minutes)
	default:
		return fmt.Sprintf("%dс", int(duration.Seconds()))
	}
}

func formatTime(t time.Time) string {
	if t.IsZero() {
		return "—"
	}
	return t.Format("02.01.2006 15:04:05")
}

// formatShortTime — компактная метка для сводки: только время, если событие
// сегодня, иначе дата и время.
func formatShortTime(t time.Time) string {
	now := time.Now()
	if t.Year() == now.Year() && t.YearDay() == now.YearDay() {
		return t.Format("15:04")
	}
	return t.Format("02.01 15:04")
}

func prepareTemplateData(stat map[string][]timeInterval) TemplateData {
	data := TemplateData{
		Users:       make([]UserStat, 0, len(stat)),
		GeneratedAt: time.Now().Format("15:04:05"),
	}

	var lastStart time.Time
	var lastUser string

	for user, intervals := range stat {
		userStat := UserStat{
			Name:     user,
			Initial:  string([]rune(user)[:1]),
			Sessions: make([]SessionInterval, 0, len(intervals)),
		}

		var userTime time.Duration
		var lastEnd time.Time

		for _, interval := range intervals {
			if interval.start.After(lastStart) {
				lastStart = interval.start
				lastUser = user
			}

			isActive := interval.end.IsZero()
			if isActive {
				userStat.HasActive = true
			} else if interval.end.After(lastEnd) {
				lastEnd = interval.end
			}

			duration := sessionDuration(interval.start, interval.end)
			userTime += duration

			sessionInterval := SessionInterval{
				IsActive:       isActive,
				StartFormatted: formatTime(interval.start),
				EndFormatted:   formatTime(interval.end),
				Duration:       formatDuration(interval.start, interval.end),
				StartUnix:      interval.start.Unix(),
				Remote:         interval.remote,
			}
			if !isActive {
				sessionInterval.EndUnix = interval.end.Unix()
			}

			userStat.Sessions = append(userStat.Sessions, sessionInterval)
		}

		userStat.TotalTime = formatTotal(userTime)
		if userStat.HasActive {
			userStat.LastSeen = "в сети"
		} else {
			userStat.LastSeen = formatTime(lastEnd)
		}

		data.Users = append(data.Users, userStat)
		data.Summary.Sessions += len(intervals)
		if userStat.HasActive {
			data.Summary.Online++
		}
	}

	sort.SliceStable(data.Users, func(i, j int) bool {
		if data.Users[i].HasActive != data.Users[j].HasActive {
			return data.Users[i].HasActive
		}
		return data.Users[i].Name < data.Users[j].Name
	})

	data.Summary.Users = len(data.Users)
	data.Summary.LastConnectUser = "—"
	if !lastStart.IsZero() {
		data.Summary.LastConnectUser = lastUser
		data.Summary.LastConnectTime = formatShortTime(lastStart)
	}

	return data
}

func authMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		unauthorized := func() {
			c.Header("WWW-Authenticate", `Basic realm="OpenVPN Statistics"`)
			c.AbortWithStatus(http.StatusUnauthorized)
		}

		auth := c.GetHeader("Authorization")
		if auth == "" {
			unauthorized()
			return
		}

		// Проверяем формат "Basic base64(username:password)"
		parts := strings.SplitN(auth, " ", 2)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Basic") {
			unauthorized()
			return
		}

		decoded, err := base64.StdEncoding.DecodeString(parts[1])
		if err != nil {
			unauthorized()
			return
		}

		credentials := strings.SplitN(string(decoded), ":", 2)
		if len(credentials) != 2 {
			unauthorized()
			return
		}

		userOK := subtle.ConstantTimeCompare([]byte(credentials[0]), []byte(config.Auth.Username))
		passOK := subtle.ConstantTimeCompare([]byte(credentials[1]), []byte(config.Auth.Password))
		if userOK != 1 || passOK != 1 {
			unauthorized()
			return
		}

		c.Next()
	}
}

func mainPage(c *gin.Context) {
	stat, err := readStat()
	if err != nil {
		data := prepareTemplateData(nil)
		data.Error = fmt.Sprintf("Не удалось прочитать лог %q: %v", config.Server.Log, err)
		c.HTML(http.StatusInternalServerError, "index.html", data)
		return
	}
	c.HTML(http.StatusOK, "index.html", prepareTemplateData(stat))
}
