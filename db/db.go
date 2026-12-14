package db

import (
	"context"
	"database/sql"
	"log"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

const (
	driverName = "pgx"

	connMaxLifetime = time.Hour
	connMaxIdleTime = 30 * time.Minute
	maxOpenConns    = 10
	maxIdleConns    = 5
	pingTimeout     = 5 * time.Second
)

func New(dsn string) *sql.DB {
	db, err := sql.Open(driverName, dsn)
	if err != nil {
		log.Panic("error while opening the database!!", err)
	}

	db.SetMaxOpenConns(maxOpenConns)
	db.SetMaxIdleConns(maxIdleConns)
	db.SetConnMaxLifetime(connMaxLifetime)
	db.SetConnMaxIdleTime(connMaxIdleTime)

	ctx, cancel := context.WithTimeout(context.Background(), pingTimeout)
	defer cancel()

	if err := db.PingContext(ctx); err != nil {
		log.Panic("could not ping database", err)
	}

	return db
}
