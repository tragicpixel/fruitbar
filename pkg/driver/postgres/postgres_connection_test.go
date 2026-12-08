package postgres

import (
	"net/url"
	"testing"
)

func TestConnectionURLHonorsPortAndEscapesCredentials(t *testing.T) {
	config := &PostgresConnectionConfig{Host: "localhost", Port: "5433", Database: "fruitbar", Username: "demo@user", Password: "p@ss:/?#", SSLMode: "require"}
	u, err := url.Parse(ConnectionURL(config))
	if err != nil {
		t.Fatal(err)
	}
	password, _ := u.User.Password()
	if u.Port() != "5433" || u.Hostname() != "localhost" || u.Path != "/fruitbar" || u.User.Username() != config.Username || password != config.Password {
		t.Fatal("connection URL lost configuration values")
	}
	if u.Query().Get("sslmode") != "require" || u.Query().Get("connect_timeout") != "3" {
		t.Fatal("missing connection options")
	}
}

func TestEnvironmentRequiresAValidPort(t *testing.T) {
	t.Setenv("FRUITBAR_DB_HOSTNAME", "localhost")
	for _, port := range []string{"", "abc", "0", "65536"} {
		t.Setenv("FRUITBAR_DB_PORT", port)
		if _, err := NewPostgresConnectionConfigFromEnv(); err == nil {
			t.Fatalf("accepted invalid port %q", port)
		}
	}
}
