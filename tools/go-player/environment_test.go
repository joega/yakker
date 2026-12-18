package main

import (
	"errors"
	"testing"
	"time"
)

func TestEnvironment(t *testing.T) {
	now := time.Now()
	e := environment{now, "wifi"}
	if wake, change := e.check(now.Add(time.Second), "", errors.New("transient")); wake || change {
		t.Fatal("probe failure caused refresh")
	}
	if wake, change := e.check(now.Add(2*time.Second), "wired", nil); wake || !change {
		t.Fatal("missed switch")
	}
	if wake, change := e.check(now.Add(time.Hour), "wired", nil); !wake || change {
		t.Fatal("missed resume")
	}
	if wake, change := e.check(now.Add(time.Hour+time.Second), "wired", nil); wake || change {
		t.Fatal("duplicate event")
	}
}
