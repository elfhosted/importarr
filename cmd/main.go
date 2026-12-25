package main

import (
    "log"

    "github.com/elfhosted/importarr/internal/config"
    "github.com/elfhosted/importarr/internal/importer"
)

func main() {
    // Load configuration
    cfg, err := config.LoadConfig()
    if err != nil {
        log.Fatalf("Failed to load config: %v", err)
    }

    // Initialize PostgreSQL writer
    postgresWriter := &importer.PostgresWriter{}
    if err := postgresWriter.OpenConnection(cfg.PostgresConnString); err != nil {
        log.Fatalf("Failed to connect to PostgreSQL: %v", err)
    }
    defer postgresWriter.Close()

    // Get the list of tables from PostgreSQL
    tables, err := postgresWriter.GetTables()
    if err != nil {
        log.Fatalf("Failed to retrieve tables from PostgreSQL: %v", err)
    }

    // Initialize SQLite reader
    sqliteReader := &importer.SQLiteReader{}
    if err := sqliteReader.OpenConnection(cfg.SQLiteConnString); err != nil {
        log.Fatalf("Failed to connect to SQLite: %v", err)
    }
    defer sqliteReader.Close()

    // Process each table. Keep going after a failure so the log shows all of
    // them, but exit non-zero at the end: a partial import must not be taken
    // for a finished one.
    failures := 0
    for _, table := range tables {
        log.Printf("Processing table: %s", table)

        // A table the app has added since the SQLite file was written
        exists, err := sqliteReader.HasTable(table)
        if err != nil {
            log.Printf("Failed to check for table %s in SQLite: %v", table, err)
            failures++
            continue
        }
        if !exists {
            log.Printf("Skipping table %s: not in the SQLite database", table)
            continue
        }

        // Read data from SQLite
        data, err := sqliteReader.ReadData(table)
        if err != nil {
            log.Printf("Failed to read data from table %s: %v", table, err)
            failures++
            continue
        }

        // Write data to PostgreSQL
        for _, row := range data {
            if err := postgresWriter.WriteData(table, row); err != nil {
                log.Printf("Failed to write data to table %s in PostgreSQL: %v", table, err)
                failures++
            }
        }

        // Update the sequence for the table (VersionInfo has no Id)
        hasID, err := postgresWriter.HasColumn(table, "Id")
        if err != nil {
            log.Printf("Failed to check table %s for an Id column: %v", table, err)
            failures++
            continue
        }
        if !hasID {
            continue
        }
        if err := postgresWriter.UpdateSequence(table, "Id"); err != nil {
            log.Printf("Failed to update sequence for table %s: %v", table, err)
            failures++
        }
    }

    if failures > 0 {
        log.Fatalf("Data import failed: %d error(s), see above", failures)
    }

    log.Println("Data import completed successfully!")
}
