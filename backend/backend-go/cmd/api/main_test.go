package main

import "testing"

func TestDjangoPBKDF2Compatibility(t *testing.T) {
	// Generated independently with Python's hashlib.pbkdf2_hmac.
	stored := "pbkdf2_sha256$120000$known-test-salt$Ql4cConjvpN5zjA/G79eOsaPRlC6mpZ5aoMWuyFJqcY="
	if !checkDjangoPassword("known-test-password", stored) {
		t.Fatal("valid Django password was rejected")
	}
	if checkDjangoPassword("wrong-password", stored) {
		t.Fatal("invalid password was accepted")
	}
	if checkDjangoPassword("known-test-password", "unsupported$hash") {
		t.Fatal("unsupported hash was accepted")
	}
}

func TestNewAdminPasswordUsesDjangoHash(t *testing.T) {
	first, err := hashDjangoPassword("sample-admin-password-123")
	if err != nil {
		t.Fatal(err)
	}
	second, err := hashDjangoPassword("sample-admin-password-123")
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Fatal("password salts must be unique")
	}
	if !checkDjangoPassword("sample-admin-password-123", first) || checkDjangoPassword("wrong-password", first) {
		t.Fatal("new hash is not compatible with Django password verification")
	}
}
