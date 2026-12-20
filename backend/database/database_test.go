package database

import (
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func TestPoolConfig(t *testing.T) {
	config, err := poolConfig("postgresql://test:dummy@localhost/ajazul_db?sslmode=disable")
	if err != nil {
		t.Fatal("valid URL rejected")
	}
	if config.MaxConns != 3 || config.MinConns != 0 ||
		config.ConnConfig.ConnectTimeout != 8*time.Second ||
		config.ConnConfig.DefaultQueryExecMode != pgx.QueryExecModeExec ||
		config.ConnConfig.StatementCacheCapacity != 0 {
		t.Fatal("unexpected pool settings")
	}
	if config.ConnConfig.TLSConfig == nil || config.ConnConfig.TLSConfig.InsecureSkipVerify ||
		len(config.ConnConfig.Fallbacks) != 0 {
		t.Fatal("TLS verification is not enforced")
	}
}

func TestInvalidURLDoesNotExposeCredentials(t *testing.T) {
	_, err := poolConfig("postgresql://test:dummy-secret@")
	if err == nil || strings.Contains(err.Error(), "dummy-secret") {
		t.Fatal("invalid URL accepted or credential exposed")
	}
}
