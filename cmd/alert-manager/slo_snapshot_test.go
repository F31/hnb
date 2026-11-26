package main

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestSLOSnapshotterWritesMinuteBucket(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectExec("INSERT INTO slo_snapshots").WillReturnResult(sqlmock.NewResult(0, 1))
	sampler := newSLOSnapshotter(db, time.Minute)
	if err := sampler.snapshot(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
