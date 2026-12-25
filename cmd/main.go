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
    matched := 0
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
        matched++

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

        // Move the table's sequences past the imported values
        columns, err := postgresWriter.SequenceColumns(table)
        if err != nil {
            log.Printf("Failed to find the sequences of table %s: %v", table, err)
            failures++
            continue
        }
        for _, column := range columns {
            if err := postgresWriter.UpdateSequence(table, column); err != nil {
                log.Printf("Failed to update sequence for table %s: %v", table, err)
                failures++
            }
        }
    }

    // A wrong path makes SQLite create an empty database, where every table
    // looks like one the app has added since
    if matched == 0 {
        log.Fatalf("Data import failed: the SQLite database has none of the PostgreSQL tables")
    }

    if failures > 0 {
        log.Fatalf("Data import failed: %d error(s), see above", failures)
    }

    log.Println("Data import completed successfully!")
}
