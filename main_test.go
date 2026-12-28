package main

import (
	"strings"
	"testing"
	"time"
)

func TestPrepareTemplateDataLastConnect(t *testing.T) {
	now := time.Now()
	early := now.Add(-3 * time.Hour)
	late := now.Add(-1 * time.Hour)

	stat := map[string][]timeInterval{
		"u1": {iv(early, early.Add(time.Minute), "1.1.1.1:1000")},
		"u2": {iv(late, time.Time{}, "2.2.2.2:2000")},
	}

	data := prepareTemplateData(stat)
	if data.Summary.LastConnectUser != "u2" {
		t.Errorf("LastConnectUser = %q, ожидалось u2", data.Summary.LastConnectUser)
	}
	if !strings.Contains(data.Summary.LastConnectTime, late.Format("15:04")) {
		t.Errorf("LastConnectTime = %q, ожидалось время %s", data.Summary.LastConnectTime, late.Format("15:04"))
	}
}

func TestPrepareTemplateDataLastConnectEmpty(t *testing.T) {
	data := prepareTemplateData(map[string][]timeInterval{})
	if data.Summary.LastConnectUser != "—" {
		t.Errorf("LastConnectUser = %q, ожидалось —", data.Summary.LastConnectUser)
	}
	if data.Summary.LastConnectTime != "" {
		t.Errorf("LastConnectTime = %q, ожидалось пусто", data.Summary.LastConnectTime)
	}
}
