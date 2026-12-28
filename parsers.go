package main

import (
	"fmt"
	"regexp"
	"time"
)

// logEntry — разобранная строка лога OpenVPN.
// instance — ключ клиентского инстанса ("user/ip:port"), одинаковый
// в строках о подключении и об отключении одного и того же клиента.
type logEntry struct {
	ts       time.Time
	user     string
	instance string
	remote   string
	msg      string
}

var (
	logLineRe     = regexp.MustCompile(`^(?:.*?\s)?(\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2})\s+(.*)$`)
	instanceRe    = regexp.MustCompile(`^([^\s/\[]+)/(\S+)\s+(.*)$`)
	commonNameRe  = regexp.MustCompile(`^(?:\S+\s+){0,2}\[([^\]]+)\]\s*(.*)$`)
	connectAddrRe = regexp.MustCompile(`Peer Connection Initiated with \[AF_INET6?\](\S+)`)
)

func parseLogLine(logLine string) (logEntry, error) {
	matches := logLineRe.FindStringSubmatch(logLine)
	if matches == nil {
		return logEntry{}, fmt.Errorf("cant parse line: %s", logLine)
	}

	// Парсим дату/время в локальном часовом поясе
	parsedTime, err := time.ParseInLocation("2006-01-02 15:04:05", matches[1], time.Local)
	if err != nil {
		return logEntry{}, fmt.Errorf("cant parse time: %v", err)
	}

	entry := logEntry{ts: parsedTime, msg: matches[2]}

	// Обычный вид строки сервера: "user/ip:port сообщение".
	// Префикс — залогиненное имя (locked CN), оно же используется
	// в строках об отключении, поэтому ключ сессии берём из него.
	if m := instanceRe.FindStringSubmatch(entry.msg); m != nil {
		entry.user = m[1]
		entry.remote = m[2]
		entry.instance = entry.user + "/" + entry.remote
		entry.msg = m[3]
		return entry, nil
	}

	// Запасной вариант: имя есть только в скобках ("[cn] Peer Connection Initiated ...")
	if m := commonNameRe.FindStringSubmatch(entry.msg); m != nil && m[1] != "AF_INET" && m[1] != "AF_INET6" {
		entry.user = m[1]
		entry.msg = m[2]
	}

	return entry, nil
}
