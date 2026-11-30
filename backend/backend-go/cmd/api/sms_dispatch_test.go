package main

import (
	"strings"
	"testing"
)

func TestSMSMessageLimits(t *testing.T) {
	if !smsMessageValid("ATELYAM kodunuz: 1234", 1) ||
		!smsMessageValid(strings.Repeat("ğ", 70), 1) ||
		!smsMessageValid(strings.Repeat("a", 160), 1) ||
		!smsMessageValid(strings.Repeat("a", 161), 2) ||
		!smsMessageValid(strings.Repeat("ğ", 320), 5) {
		t.Fatal("a valid message was rejected")
	}
	if smsMessageValid("", 1) || smsMessageValid(strings.Repeat("ğ", 321), 5) ||
		smsMessageValid(strings.Repeat("a", 320), 1) ||
		smsMessageValid(strings.Repeat("😀", 81), 1) ||
		smsMessageValid("hello", 0) || smsMessageValid("hello", 6) ||
		smsMessageValid("bad\x00message", 1) {
		t.Fatal("an invalid message or part count was accepted")
	}
}
