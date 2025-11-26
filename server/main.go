package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

type Metric struct {
	AgentName string    `json:"agent_name"`
	CPUUsage  float64   `json:"cpu_usage"`
	MemUsage  float64   `json:"mem_usage"`
	Timestamp time.Time `json:"timestamp"`
}

var db *sql.DB

func main() {
	if err := initDB(); err != nil {
		log.Fatalf("Failed to initialize database: %v", err)
	}
	defer db.Close()

	go startUDPServer()

	http.HandleFunc("/metrics", metricsHandler)
	http.HandleFunc("/health", healthHandler)

	fmt.Println("HTTP server is listening on :8080")
	if err := http.ListenAndServe(":8080", nil); err != nil {
		log.Fatalf("Failed to start HTTP server: %v", err)
	}
}

func initDB() error {
	var err error
	db, err = sql.Open("sqlite3", "./metrics_history.db")
	if err != nil {
		return err
	}

	createTableSQL := `
    CREATE TABLE IF NOT EXISTS metric_history (
        id INTEGER PRIMARY KEY AUTOINCREMENT,
        agent_name TEXT NOT NULL,
        cpu_usage REAL NOT NULL,
        mem_usage REAL NOT NULL,
        timestamp DATETIME NOT NULL
    );`
	if _, err := db.Exec(createTableSQL); err != nil {
		return err
	}

	createIndexSQL := `
    CREATE INDEX IF NOT EXISTS idx_agent_timestamp ON metric_history (agent_name, timestamp DESC);`
	_, err = db.Exec(createIndexSQL)
	return err
}

func startUDPServer() {
	addr, err := net.ResolveUDPAddr("udp", ":8125")
	if err != nil {
		log.Fatalf("UDP resolve error: %v", err)
	}
	conn, err := net.ListenUDP("udp", addr)
	if err != nil {
		log.Fatalf("UDP listen error: %v", err)
	}
	defer conn.Close()
	fmt.Println("UDP server is listening on :8125")

	buffer := make([]byte, 1024)

	for {
		n, _, err := conn.ReadFromUDP(buffer)
		if err != nil {
			continue
		}

		var metric Metric
		if err := json.Unmarshal(buffer[:n], &metric); err != nil {
			log.Printf("Error unmarshalling metric: %v", err)
			continue
		}

		insertSQL := `INSERT INTO metric_history (agent_name, cpu_usage, mem_usage, timestamp) VALUES (?, ?, ?, ?)`

		_, err = db.Exec(insertSQL, metric.AgentName, metric.CPUUsage, metric.MemUsage, metric.Timestamp)
		if err != nil {
			log.Printf("Error inserting metric to database: %v", err)
			continue
		}

		// Логику можно оставить, но теперь она означает "сохранили новую точку данных".
		log.Printf("Inserted metric from %s: CPU=%.2f%%, Mem=%.2f%%",
			metric.AgentName, metric.CPUUsage, metric.MemUsage)
	}
}

func metricsHandler(w http.ResponseWriter, r *http.Request) {
	query := `
        SELECT t1.agent_name, t1.cpu_usage, t1.mem_usage, t1.timestamp
        FROM metric_history t1
        JOIN (
            SELECT agent_name, MAX(timestamp) AS max_timestamp
            FROM metric_history
            GROUP BY agent_name
        ) t2 ON t1.agent_name = t2.agent_name AND t1.timestamp = t2.max_timestamp;`

	rows, err := db.Query(query)
	if err != nil {
		http.Error(w, "Failed to query latest metrics", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	metricsStore := make(map[string]Metric)
	for rows.Next() {
		var m Metric
		if err := rows.Scan(&m.AgentName, &m.CPUUsage, &m.MemUsage, &m.Timestamp); err != nil {
			log.Printf("Error scanning row: %v", err)
			continue
		}
		metricsStore[m.AgentName] = m
	}

	if err := rows.Err(); err != nil {
		http.Error(w, "Error iterating rows", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(metricsStore)
}

func healthHandler(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
	fmt.Fprintln(w, `{"status": "ok"}`)
}
