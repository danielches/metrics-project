package main

import (
	"encoding/json"
	"log"
	"net"
	"os"
	"time"

	"github.com/shirou/gopsutil/v3/cpu"
	"github.com/shirou/gopsutil/v3/mem"
)

type Metric struct {
	AgentName string    `json:"agent_name"`
	CPUUsage  float64   `json:"cpu_usage"`
	MemUsage  float64   `json:"mem_usage"`
	Timestamp time.Time `json:"timestamp"`
}

func main() {
	serverAddr := "127.0.0.1:8125"

	conn, err := net.Dial("udp", serverAddr)
	if err != nil {
		log.Fatalf("Failed to connect to UDP server: %v", err)
	}
	defer conn.Close()

	agentName, err := os.Hostname()
	if err != nil {
		agentName = "unknown-agent"
	}
	log.Printf("Starting agent: %s", agentName)

	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		cpuPercent, err := cpu.Percent(time.Second, false)
		if err != nil {
			log.Printf("Error getting CPU usage: %v", err)
			continue
		}

		memInfo, err := mem.VirtualMemory()
		if err != nil {
			log.Printf("Error getting memory usage: %v", err)
			continue
		}

		metric := Metric{
			AgentName: agentName,
			CPUUsage:  cpuPercent[0],
			MemUsage:  memInfo.UsedPercent,
			Timestamp: time.Now(),
		}

		metricJSON, err := json.Marshal(metric)
		if err != nil {
			log.Printf("Error marshalling metric: %v", err)
			continue
		}

		if _, err := conn.Write(metricJSON); err != nil {
			log.Printf("Error sending metric via UDP: %v", err)
		} else {
			log.Printf("Metric sent: CPU=%.2f%%, Mem=%.2f%%", metric.CPUUsage, metric.MemUsage)
		}
	}
}
