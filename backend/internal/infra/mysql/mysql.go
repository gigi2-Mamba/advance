package mysql

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	_ "github.com/go-sql-driver/mysql"

	"rag-agent/internal/config"
)

var db *sql.DB

// Init 初始化 MySQL 连接池并探活。返回 nil 表示连接成功。
func Init(ctx context.Context, cfg config.MySQLConfig) error {
	if cfg.DSN == "" {
		return nil // MySQL 不是必选依赖
	}

	conn, err := sql.Open("mysql", cfg.DSN)
	if err != nil {
		return fmt.Errorf("mysql: open failed: %w", err)
	}

	if cfg.MaxOpenConns > 0 {
		conn.SetMaxOpenConns(cfg.MaxOpenConns)
	}
	if cfg.MaxIdleConns > 0 {
		conn.SetMaxIdleConns(cfg.MaxIdleConns)
	}
	if cfg.ConnMaxSeconds > 0 {
		conn.SetConnMaxLifetime(time.Duration(cfg.ConnMaxSeconds) * time.Second)
	}

	if err := conn.PingContext(ctx); err != nil {
		return fmt.Errorf("mysql: ping failed: %w", err)
	}

	db = conn
	return nil
}

// DB 返回全局 MySQL 连接池。Init 之后调用，未初始化返回 nil。
func DB() *sql.DB {
	return db
}

// Close 关闭 MySQL 连接池。
func Close() error {
	if db != nil {
		return db.Close()
	}
	return nil
}
