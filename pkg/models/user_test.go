package models

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestUserJSONAcceptsPasswordButNeverReturnsIt(t *testing.T) {
	var user User
	if err := json.Unmarshal([]byte(`{"name":"admin","password":"secret123!","role":"admin"}`), &user); err != nil {
		t.Fatal(err)
	}
	if user.Password != "secret123!" {
		t.Fatal("password input not decoded")
	}
	user.Password = "$2a$10$privatehash"
	user.AuthVersion = 12345
	body, err := json.Marshal(user)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(body), "password") || strings.Contains(string(body), "privatehash") || strings.Contains(string(body), "12345") || strings.Contains(string(body), "AuthVersion") {
		t.Fatalf("credential leaked: %s", body)
	}
}

func TestUserPasswordAndPartialUpdateValidation(t *testing.T) {
	user := User{Name: "admin", Password: "secret123!", Role: "admin"}
	if err := user.IsValid(); err != nil {
		t.Fatal(err)
	}
	user.Password = strings.Repeat("界", 24) + "1!"
	if err := user.IsValid(); err == nil {
		t.Fatal("accepted password exceeding bcrypt byte limit")
	}
	user.Password = ""
	if err := user.IsValid(); err == nil {
		t.Fatal("create accepted missing password")
	}
	if err := user.ValidatePartialUserUpdate([]string{"name", "role", "password"}); err != nil {
		t.Fatalf("blank password update should preserve existing hash: %v", err)
	}
	if err := user.ValidatePartialUserUpdate([]string{"id"}); err == nil {
		t.Fatal("accepted forbidden update field")
	}
	user.Name = "   "
	if err := user.ValidatePartialUserUpdate([]string{"name"}); err == nil {
		t.Fatal("accepted blank name")
	}
}
