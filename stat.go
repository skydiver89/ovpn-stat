package main

import (
	"bufio"
	"io"
	"os"
	"strings"
	"time"
)

// Строки лога (PUSH_REPLY, OPTIONS IMPORT) бывают длиннее 64 КБ,
// которые bufio.Scanner допускает по умолчанию.
const maxLogLineSize = 1 << 20

type timeInterval struct {
	start  time.Time
	end    time.Time
	remote string
}

type session struct {
	user     string
	instance string
	remote   string
	start    time.Time
	end      time.Time
}

// Сообщения, после которых клиентский инстанс больше не живёт.
// Кроме SIGUSR1 сюда попадают SIGTERM/SIGHUP ("client-instance exiting"),
// обрыв TCP, таймауты и фатальные ошибки TLS.
var disconnectMarkers = []string{
	"] received, client-instance exiting",
	"] received, client-instance restarting",
	"] received, process exiting",
	"Connection reset, restarting",
	"Inactivity timeout",
	"Fatal TLS error",
	"Fatal decryption error",
	"Network unreachable, restarting",
	"Server poll timeout, restarting",
	"TLS Error: TLS handshake failed",
	"TLS Error: TLS key negotiation failed",
}

type statBuilder struct {
	sessions    []*session
	open        map[string][]*session
	duplicateCN bool
}

func newStatBuilder(duplicateCN bool) *statBuilder {
	return &statBuilder{
		open:        make(map[string][]*session),
		duplicateCN: duplicateCN,
	}
}

func (b *statBuilder) findOpen(user, instance string) *session {
	for _, s := range b.open[user] {
		if s.instance == instance {
			return s
		}
	}
	return nil
}

func (b *statBuilder) close(s *session, ts time.Time) {
	if !s.end.IsZero() {
		return
	}
	s.end = ts
	list := b.open[s.user]
	for i, item := range list {
		if item == s {
			b.open[s.user] = append(list[:i], list[i+1:]...)
			break
		}
	}
	if len(b.open[s.user]) == 0 {
		delete(b.open, s.user)
	}
}

func (b *statBuilder) connect(e logEntry) {
	// Первое подключение после старта сервера пишется без префикса "user/":
	// "ip:port [cn] Peer Connection Initiated with [AF_INET]ip:port".
	// Ключ инстанса собираем из адреса в сообщении, иначе все такие сессии
	// слипаются в один пустой ключ и последующие отключения (они уже с
	// префиксом) не находят свою сессию.
	if e.instance == "" {
		if m := connectAddrRe.FindStringSubmatch(e.msg); m != nil {
			e.remote = m[1]
			e.instance = e.user + "/" + m[1]
		}
	}

	// Тот же инстанс объявил соединение повторно (смена адреса, повторное
	// рукопожатие) — сессия продолжается, новую не заводим.
	if s := b.findOpen(e.user, e.instance); s != nil {
		s.remote = e.remote
		return
	}

	// Без --duplicate-cn сервер не держит две сессии одного пользователя:
	// новое подключение означает, что предыдущие оборвались. Предупреждение
	// "MULTI: new connection by client ... will cause previous active sessions
	// ... to be dropped" отдельно не обрабатываем: OpenVPN пишет его только
	// в этом режиме (multi_delete_dup) и уже после строки о подключении,
	// причём без префикса инстанса — закрывать по нему нельзя, попадёт и новая
	// сессия.
	if !b.duplicateCN {
		for _, s := range append([]*session(nil), b.open[e.user]...) {
			b.close(s, e.ts)
		}
	}

	s := &session{user: e.user, instance: e.instance, remote: e.remote, start: e.ts}
	b.sessions = append(b.sessions, s)
	b.open[e.user] = append(b.open[e.user], s)
}

func (b *statBuilder) disconnect(e logEntry) {
	s := b.findOpen(e.user, e.instance)
	if s == nil {
		list := b.open[e.user]
		if len(list) == 0 {
			return
		}
		// Адрес клиента мог смениться (--float): закрываем самую старую
		// открытую сессию пользователя, иначе она останется активной навсегда.
		s = list[0]
	}
	b.close(s, e.ts)
}

// "peer N (user) floated from <старый адрес> to <новый адрес>"
func (b *statBuilder) float(e logEntry) {
	s := b.findOpen(e.user, e.instance)
	if s == nil {
		return
	}
	fields := strings.Fields(e.msg)
	if len(fields) == 0 {
		return
	}
	addr := fields[len(fields)-1]
	s.instance = e.user + "/" + addr
	s.remote = addr
}

func (b *statBuilder) closeAll(ts time.Time) {
	for user, list := range b.open {
		for _, s := range list {
			s.end = ts
		}
		delete(b.open, user)
	}
}

func isDisconnect(msg string) bool {
	for _, marker := range disconnectMarkers {
		if strings.Contains(msg, marker) {
			return true
		}
	}
	return false
}

func (b *statBuilder) process(e logEntry) {
	switch {
	case strings.Contains(e.msg, "Peer Connection Initiated"):
		if e.user != "" {
			b.connect(e)
		}
	case strings.Contains(e.msg, "floated from"):
		if e.user != "" {
			b.float(e)
		}
	case isDisconnect(e.msg):
		switch {
		case e.user != "":
			b.disconnect(e)
		case strings.Contains(e.msg, "process exiting"):
			b.closeAll(e.ts)
		}
	case strings.Contains(e.msg, "Initialization Sequence Completed"):
		// Перезапуск сервера: все прежние сессии оборвались.
		b.closeAll(e.ts)
	}
}

func (b *statBuilder) result() map[string][]timeInterval {
	stat := make(map[string][]timeInterval)
	for _, s := range b.sessions {
		stat[s.user] = append(stat[s.user], timeInterval{start: s.start, end: s.end, remote: s.remote})
	}
	return stat
}

func collectStat(r io.Reader, duplicateCN bool) (map[string][]timeInterval, error) {
	builder := newStatBuilder(duplicateCN)

	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), maxLogLineSize)
	for scanner.Scan() {
		entry, err := parseLogLine(scanner.Text())
		if err != nil {
			continue
		}
		builder.process(entry)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}

	return builder.result(), nil
}

func readStat() (map[string][]timeInterval, error) {
	f, err := os.Open(config.Server.Log)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	return collectStat(f, config.Server.DuplicateCN)
}
