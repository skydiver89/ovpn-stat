package main

import (
	"testing"
	"time"
)

func TestParseLogLine(t *testing.T) {
	cases := []struct {
		name     string
		line     string
		wantUser string
		wantInst string
		wantMsg  string
		wantTime time.Time
		wantErr  bool
	}{
		{
			name:     "подключение с префиксом инстанса",
			line:     "2026-01-18 20:22:45 user1/10.0.0.1:5000 [user1] Peer Connection Initiated with [AF_INET]10.0.0.1:5000",
			wantUser: "user1",
			wantInst: "user1/10.0.0.1:5000",
			wantMsg:  "[user1] Peer Connection Initiated with [AF_INET]10.0.0.1:5000",
			wantTime: time.Date(2026, 1, 18, 20, 22, 45, 0, time.Local),
		},
		{
			name:     "отключение без скобок",
			line:     "2026-01-18 20:27:15 user1/10.0.0.1:5000 SIGTERM[hard,ovpn-dco: ping expired] received, client-instance exiting",
			wantUser: "user1",
			wantInst: "user1/10.0.0.1:5000",
			wantMsg:  "SIGTERM[hard,ovpn-dco: ping expired] received, client-instance exiting",
			wantTime: time.Date(2026, 1, 18, 20, 27, 15, 0, time.Local),
		},
		{
			name:     "имя в скобках отличается от префикса",
			line:     "2026-01-18 20:22:45 authuser/10.0.0.1:5000 [cert-cn] Peer Connection Initiated with [AF_INET]10.0.0.1:5000",
			wantUser: "authuser",
			wantInst: "authuser/10.0.0.1:5000",
			wantMsg:  "[cert-cn] Peer Connection Initiated with [AF_INET]10.0.0.1:5000",
			wantTime: time.Date(2026, 1, 18, 20, 22, 45, 0, time.Local),
		},
		{
			name:     "только имя в скобках",
			line:     "2026-01-18 20:22:45 [user1] Peer Connection Initiated with [AF_INET]10.0.0.1:5000",
			wantUser: "user1",
			wantInst: "",
			wantMsg:  "Peer Connection Initiated with [AF_INET]10.0.0.1:5000",
			wantTime: time.Date(2026, 1, 18, 20, 22, 45, 0, time.Local),
		},
		{
			name:     "syslog-префикс",
			line:     "Jan 18 20:22:45 gw openvpn[123]: 2026-01-18 20:22:45 user1/10.0.0.1:5000 SIGUSR1[soft,ping-restart] received, client-instance restarting",
			wantUser: "user1",
			wantInst: "user1/10.0.0.1:5000",
			wantMsg:  "SIGUSR1[soft,ping-restart] received, client-instance restarting",
			wantTime: time.Date(2026, 1, 18, 20, 22, 45, 0, time.Local),
		},
		{
			name:     "префикс с rx-peer-id",
			line:     "2026-01-18 20:22:45 user1/10.0.0.1:5000 rx-peer-id=3 MULTI: Learn: 10.8.0.2",
			wantUser: "user1",
			wantInst: "user1/10.0.0.1:5000",
			wantMsg:  "rx-peer-id=3 MULTI: Learn: 10.8.0.2",
			wantTime: time.Date(2026, 1, 18, 20, 22, 45, 0, time.Local),
		},
		{
			name:     "строка без пользователя",
			line:     "2026-01-18 20:00:00 Initialization Sequence Completed",
			wantUser: "",
			wantInst: "",
			wantMsg:  "Initialization Sequence Completed",
			wantTime: time.Date(2026, 1, 18, 20, 0, 0, 0, time.Local),
		},
		{
			name:    "строка без времени",
			line:    "user1/10.0.0.1:5000 Peer Connection Initiated",
			wantErr: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			entry, err := parseLogLine(tc.line)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("ожидалась ошибка разбора строки %q", tc.line)
				}
				return
			}
			if err != nil {
				t.Fatalf("неожиданная ошибка: %v", err)
			}
			if entry.user != tc.wantUser {
				t.Errorf("user = %q, ожидалось %q", entry.user, tc.wantUser)
			}
			if entry.instance != tc.wantInst {
				t.Errorf("instance = %q, ожидалось %q", entry.instance, tc.wantInst)
			}
			if entry.msg != tc.wantMsg {
				t.Errorf("msg = %q, ожидалось %q", entry.msg, tc.wantMsg)
			}
			if !entry.ts.Equal(tc.wantTime) {
				t.Errorf("ts = %v, ожидалось %v", entry.ts, tc.wantTime)
			}
		})
	}
}
