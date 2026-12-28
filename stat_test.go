package main

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func at(hour, min, sec int) time.Time {
	return time.Date(2026, 1, 18, hour, min, sec, 0, time.Local)
}

func iv(start, end time.Time, remote string) timeInterval {
	return timeInterval{start: start, end: end, remote: remote}
}

func TestCollectStat(t *testing.T) {
	cases := []struct {
		name        string
		log         string
		duplicateCN bool
		want        map[string][]timeInterval
	}{
		{
			name: "SIGUSR1 закрывает сессию",
			log: `2026-01-18 10:00:00 u1/1.1.1.1:1000 [u1] Peer Connection Initiated with [AF_INET]1.1.1.1:1000
2026-01-18 10:05:00 u1/1.1.1.1:1000 SIGUSR1[soft,ping-restart] received, client-instance restarting`,
			want: map[string][]timeInterval{"u1": {iv(at(10, 0, 0), at(10, 5, 0), "1.1.1.1:1000")}},
		},
		{
			name: "SIGTERM от DCO закрывает сессию",
			log: `2026-01-18 10:00:00 u1/1.1.1.1:1000 [u1] Peer Connection Initiated with [AF_INET]1.1.1.1:1000
2026-01-18 10:05:00 u1/1.1.1.1:1000 SIGTERM[hard,ovpn-dco: ping expired] received, client-instance exiting`,
			want: map[string][]timeInterval{"u1": {iv(at(10, 0, 0), at(10, 5, 0), "1.1.1.1:1000")}},
		},
		{
			name: "SIGTERM при ошибке авторизации закрывает сессию",
			log: `2026-01-18 10:00:00 u1/1.1.1.1:1000 [u1] Peer Connection Initiated with [AF_INET]1.1.1.1:1000
2026-01-18 10:05:00 u1/1.1.1.1:1000 SIGTERM[soft,auth-failure] received, client-instance exiting`,
			want: map[string][]timeInterval{"u1": {iv(at(10, 0, 0), at(10, 5, 0), "1.1.1.1:1000")}},
		},
		{
			name: "имя пользователя и CN сертификата различаются",
			log: `2026-01-18 10:00:00 authuser/1.1.1.1:1000 [cert-cn] Peer Connection Initiated with [AF_INET]1.1.1.1:1000
2026-01-18 10:05:00 authuser/1.1.1.1:1000 SIGTERM[hard,] received, client-instance exiting`,
			want: map[string][]timeInterval{"authuser": {iv(at(10, 0, 0), at(10, 5, 0), "1.1.1.1:1000")}},
		},
		{
			name: "обрыв TCP закрывает сессию",
			log: `2026-01-18 10:00:00 u1/1.1.1.1:1000 [u1] Peer Connection Initiated with [AF_INET]1.1.1.1:1000
2026-01-18 10:05:00 u1/1.1.1.1:1000 Connection reset, restarting [0]`,
			want: map[string][]timeInterval{"u1": {iv(at(10, 0, 0), at(10, 5, 0), "1.1.1.1:1000")}},
		},
		{
			name: "таймаут неактивности закрывает сессию",
			log: `2026-01-18 10:00:00 u1/1.1.1.1:1000 [u1] Peer Connection Initiated with [AF_INET]1.1.1.1:1000
2026-01-18 10:05:00 u1/1.1.1.1:1000 Inactivity timeout (--ping-restart), restarting`,
			want: map[string][]timeInterval{"u1": {iv(at(10, 0, 0), at(10, 5, 0), "1.1.1.1:1000")}},
		},
		{
			name: "ошибка TLS закрывает сессию",
			log: `2026-01-18 10:00:00 u1/1.1.1.1:1000 [u1] Peer Connection Initiated with [AF_INET]1.1.1.1:1000
2026-01-18 10:05:00 u1/1.1.1.1:1000 TLS Error: TLS key negotiation failed to occur within 60 seconds (check your network connectivity)`,
			want: map[string][]timeInterval{"u1": {iv(at(10, 0, 0), at(10, 5, 0), "1.1.1.1:1000")}},
		},
		{
			name: "две одновременные сессии с --duplicate-cn",
			log: `2026-01-18 10:00:00 u1/1.1.1.1:1000 [u1] Peer Connection Initiated with [AF_INET]1.1.1.1:1000
2026-01-18 10:01:00 u1/2.2.2.2:2000 [u1] Peer Connection Initiated with [AF_INET]2.2.2.2:2000
2026-01-18 10:05:00 u1/1.1.1.1:1000 SIGUSR1[soft,ping-restart] received, client-instance restarting`,
			duplicateCN: true,
			want: map[string][]timeInterval{"u1": {
				iv(at(10, 0, 0), at(10, 5, 0), "1.1.1.1:1000"),
				iv(at(10, 1, 0), time.Time{}, "2.2.2.2:2000"),
			}},
		},
		{
			name: "переподключение закрывает прежнюю сессию",
			log: `2026-01-18 10:00:00 u1/1.1.1.1:1000 [u1] Peer Connection Initiated with [AF_INET]1.1.1.1:1000
2026-01-18 10:05:00 u1/2.2.2.2:2000 [u1] Peer Connection Initiated with [AF_INET]2.2.2.2:2000`,
			want: map[string][]timeInterval{"u1": {
				iv(at(10, 0, 0), at(10, 5, 0), "1.1.1.1:1000"),
				iv(at(10, 5, 0), time.Time{}, "2.2.2.2:2000"),
			}},
		},
		{
			name: "MULTI-предупреждение без префикса не закрывает новую сессию",
			log: `2026-01-18 10:00:00 u1/1.1.1.1:1000 [u1] Peer Connection Initiated with [AF_INET]1.1.1.1:1000
2026-01-18 10:05:00 2.2.2.2:2000 [u1] Peer Connection Initiated with [AF_INET]2.2.2.2:2000
2026-01-18 10:05:00 MULTI: new connection by client 'u1' will cause previous active sessions by this client to be dropped.  Remember to use the --duplicate-cn option if you want multiple clients using the same certificate or username to concurrently connect.
2026-01-18 10:10:00 u1/2.2.2.2:2000 SIGUSR1[soft,ping-restart] received, client-instance restarting`,
			want: map[string][]timeInterval{"u1": {
				iv(at(10, 0, 0), at(10, 5, 0), "1.1.1.1:1000"),
				iv(at(10, 5, 0), at(10, 10, 0), "2.2.2.2:2000"),
			}},
		},
		{
			name: "подключение без префикса инстанса закрывается строкой с префиксом",
			log: `2026-01-18 10:00:00 Initialization Sequence Completed
2026-01-18 10:00:05 1.1.1.1:1000 [u1] Peer Connection Initiated with [AF_INET]1.1.1.1:1000
2026-01-18 10:05:00 u1/1.1.1.1:1000 Connection reset, restarting [0]
2026-01-18 10:05:00 u1/1.1.1.1:1000 SIGUSR1[soft,connection-reset] received, client-instance restarting`,
			want: map[string][]timeInterval{"u1": {iv(at(10, 0, 5), at(10, 5, 0), "1.1.1.1:1000")}},
		},
		{
			name: "смена сети: подключения без префикса не слипаются",
			log: `2026-01-18 10:00:00 1.1.1.1:1000 [u1] Peer Connection Initiated with [AF_INET]1.1.1.1:1000
2026-01-18 10:05:00 u1/1.1.1.1:1000 Connection reset, restarting [0]
2026-01-18 10:05:00 u1/1.1.1.1:1000 SIGUSR1[soft,connection-reset] received, client-instance restarting
2026-01-18 10:05:10 2.2.2.2:2000 [u1] Peer Connection Initiated with [AF_INET]2.2.2.2:2000
2026-01-18 10:06:00 1.1.1.1:3000 [u1] Peer Connection Initiated with [AF_INET]1.1.1.1:3000
2026-01-18 10:06:00 MULTI: new connection by client 'u1' will cause previous active sessions by this client to be dropped.  Remember to use the --duplicate-cn option if you want multiple clients using the same certificate or username to concurrently connect.
2026-01-18 10:09:00 u1/1.1.1.1:3000 Connection reset, restarting [-1]
2026-01-18 10:09:00 u1/1.1.1.1:3000 SIGUSR1[soft,connection-reset] received, client-instance restarting
2026-01-18 10:09:01 3.3.3.3:4000 [u1] Peer Connection Initiated with [AF_INET]3.3.3.3:4000`,
			want: map[string][]timeInterval{"u1": {
				iv(at(10, 0, 0), at(10, 5, 0), "1.1.1.1:1000"),
				iv(at(10, 5, 10), at(10, 6, 0), "2.2.2.2:2000"),
				iv(at(10, 6, 0), at(10, 9, 0), "1.1.1.1:3000"),
				iv(at(10, 9, 1), time.Time{}, "3.3.3.3:4000"),
			}},
		},
		{
			name: "смена адреса продолжает ту же сессию",
			log: `2026-01-18 10:00:00 u1/1.1.1.1:1000 [u1] Peer Connection Initiated with [AF_INET]1.1.1.1:1000
2026-01-18 10:05:00 u1/1.1.1.1:1000 peer 0 (u1) floated from 1.1.1.1:1000 to 2.2.2.2:2000
2026-01-18 10:05:00 u1/2.2.2.2:2000 [u1] Peer Connection Initiated with [AF_INET]2.2.2.2:2000
2026-01-18 10:10:00 u1/2.2.2.2:2000 SIGUSR1[soft,ping-restart] received, client-instance restarting`,
			want: map[string][]timeInterval{"u1": {iv(at(10, 0, 0), at(10, 10, 0), "2.2.2.2:2000")}},
		},
		{
			name: "отключение с нового адреса без строки floated",
			log: `2026-01-18 10:00:00 u1/1.1.1.1:1000 [u1] Peer Connection Initiated with [AF_INET]1.1.1.1:1000
2026-01-18 10:10:00 u1/2.2.2.2:2000 SIGUSR1[soft,ping-restart] received, client-instance restarting`,
			duplicateCN: true,
			want:        map[string][]timeInterval{"u1": {iv(at(10, 0, 0), at(10, 10, 0), "1.1.1.1:1000")}},
		},
		{
			name: "остановка сервера закрывает все сессии",
			log: `2026-01-18 10:00:00 u1/1.1.1.1:1000 [u1] Peer Connection Initiated with [AF_INET]1.1.1.1:1000
2026-01-18 10:01:00 u2/2.2.2.2:2000 [u2] Peer Connection Initiated with [AF_INET]2.2.2.2:2000
2026-01-18 10:05:00 SIGTERM[hard,] received, process exiting`,
			want: map[string][]timeInterval{
				"u1": {iv(at(10, 0, 0), at(10, 5, 0), "1.1.1.1:1000")},
				"u2": {iv(at(10, 1, 0), at(10, 5, 0), "2.2.2.2:2000")},
			},
		},
		{
			name: "перезапуск сервера закрывает прежние сессии",
			log: `2026-01-18 10:00:00 u1/1.1.1.1:1000 [u1] Peer Connection Initiated with [AF_INET]1.1.1.1:1000
2026-01-18 10:05:00 Initialization Sequence Completed
2026-01-18 10:06:00 u1/1.1.1.1:1000 [u1] Peer Connection Initiated with [AF_INET]1.1.1.1:1000`,
			want: map[string][]timeInterval{"u1": {
				iv(at(10, 0, 0), at(10, 5, 0), "1.1.1.1:1000"),
				iv(at(10, 6, 0), time.Time{}, "1.1.1.1:1000"),
			}},
		},
		{
			name: "отключение без начала сессии игнорируется",
			log:  `2026-01-18 10:05:00 u1/1.1.1.1:1000 SIGUSR1[soft,ping-restart] received, client-instance restarting`,
			want: map[string][]timeInterval{},
		},
		{
			name: "повторное отключение не меняет закрытую сессию",
			log: `2026-01-18 10:00:00 u1/1.1.1.1:1000 [u1] Peer Connection Initiated with [AF_INET]1.1.1.1:1000
2026-01-18 10:05:00 u1/1.1.1.1:1000 SIGUSR1[soft,ping-restart] received, client-instance restarting
2026-01-18 10:06:00 u1/1.1.1.1:1000 SIGTERM[hard,] received, client-instance exiting`,
			want: map[string][]timeInterval{"u1": {iv(at(10, 0, 0), at(10, 5, 0), "1.1.1.1:1000")}},
		},
		{
			name: "повторное рукопожатие того же инстанса не дробит сессию",
			log: `2026-01-18 10:00:00 u1/1.1.1.1:1000 [u1] Peer Connection Initiated with [AF_INET]1.1.1.1:1000
2026-01-18 10:30:00 u1/1.1.1.1:1000 [u1] Peer Connection Initiated with [AF_INET]1.1.1.1:1000
2026-01-18 11:00:00 u1/1.1.1.1:1000 SIGUSR1[soft,ping-restart] received, client-instance restarting`,
			want: map[string][]timeInterval{"u1": {iv(at(10, 0, 0), at(11, 0, 0), "1.1.1.1:1000")}},
		},
		{
			name: "активная сессия остаётся открытой",
			log:  `2026-01-18 10:00:00 u1/1.1.1.1:1000 [u1] Peer Connection Initiated with [AF_INET]1.1.1.1:1000`,
			want: map[string][]timeInterval{"u1": {iv(at(10, 0, 0), time.Time{}, "1.1.1.1:1000")}},
		},
		{
			name: "пользователи не путаются между собой",
			log: `2026-01-18 10:00:00 u1/1.1.1.1:1000 [u1] Peer Connection Initiated with [AF_INET]1.1.1.1:1000
2026-01-18 10:01:00 u2/2.2.2.2:2000 [u2] Peer Connection Initiated with [AF_INET]2.2.2.2:2000
2026-01-18 10:05:00 u2/2.2.2.2:2000 SIGTERM[hard,] received, client-instance exiting`,
			want: map[string][]timeInterval{
				"u1": {iv(at(10, 0, 0), time.Time{}, "1.1.1.1:1000")},
				"u2": {iv(at(10, 1, 0), at(10, 5, 0), "2.2.2.2:2000")},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := collectStat(strings.NewReader(tc.log), tc.duplicateCN)
			if err != nil {
				t.Fatalf("неожиданная ошибка: %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("результат:\n%v\nожидалось:\n%v", got, tc.want)
			}
		})
	}
}

func TestCollectStatLongLine(t *testing.T) {
	long := "2026-01-18 10:02:00 u1/1.1.1.1:1000 SENT CONTROL [u1]: 'PUSH_REPLY," + strings.Repeat("route 10.0.0.0 255.255.255.0,", 5000) + "'"
	log := "2026-01-18 10:00:00 u1/1.1.1.1:1000 [u1] Peer Connection Initiated with [AF_INET]1.1.1.1:1000\n" +
		long + "\n" +
		"2026-01-18 10:05:00 u1/1.1.1.1:1000 SIGTERM[hard,] received, client-instance exiting\n"

	got, err := collectStat(strings.NewReader(log), false)
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	want := map[string][]timeInterval{"u1": {iv(at(10, 0, 0), at(10, 5, 0), "1.1.1.1:1000")}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("результат:\n%v\nожидалось:\n%v", got, want)
	}
}
