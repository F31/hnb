package main

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/prometheus/client_golang/prometheus/testutil"
)

func TestReadinessMetricsReflectPostgresAndNATS(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.MonitorPingsOption(true))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectPing()
	probeReadiness(context.Background(), db, func() bool { return true })
	if got := testutil.ToFloat64(componentReady.WithLabelValues("postgres")); got != 1 {
		t.Fatalf("postgres gauge = %v", got)
	}
	if got := testutil.ToFloat64(componentReady.WithLabelValues("nats")); got != 1 {
		t.Fatalf("nats gauge = %v", got)
	}

	mock.ExpectPing().WillReturnError(errors.New("postgres down"))
	probeReadiness(context.Background(), db, func() bool { return false })
	if got := testutil.ToFloat64(componentReady.WithLabelValues("postgres")); got != 0 {
		t.Fatalf("postgres gauge after failure = %v", got)
	}
	if got := testutil.ToFloat64(componentReady.WithLabelValues("nats")); got != 0 {
		t.Fatalf("nats gauge after failure = %v", got)
	}
}
