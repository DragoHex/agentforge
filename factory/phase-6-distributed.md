# Phase 6: Distributed Multi-Node Transport & Mesh Fleet (Deferred)

Technical specification for Phase 6: scaling the software factory from a single workstation to multiple networked physical machines (GPU boxes, CPU build runners, and remote developer laptops) using an encrypted Tailscale mesh and a lightweight NATS JetStream message bus.

> **Status**: **Deferred**. Execution in Phases 1–4 runs entirely on a single machine. Phase 6 activates when horizontal scaling across multiple physical nodes is required.

---

## 1. Phase Objectives & Boundaries

- **Transport Mesh**: Connect distributed physical machines securely without public port-forwarding or public IP exposure.
- **Message Broker**: Deploy **NATS JetStream** for durable, low-latency task queueing, worker heartbeats, and log streaming.
- **Worker Daemon**: Single static Go binary (`cmd/factory-worker/main.go`) running as a systemd service on remote machines.
- **Fault Tolerance**: Automatic worker heartbeats and leases. If a worker drops network connection, uncompleted tasks immediately requeue to healthy nodes.
- **External Enterprise A2A Gateway**: Bridge remote corporate agents into the factory via A2A.

---

## 2. Distributed Fleet Topology

```mermaid
flowchart TD
    subgraph ControlPlane [Control Plane: Primary Server / Head Node]
        Intake["Issue Intake & Task Scheduler"]
        NATS["NATS JetStream Broker (:4222)"]
        StateDB[(Central SQLite / PostgreSQL)]
        A2AGateway["External Enterprise A2A Gateway"]
    end

    subgraph OverlayMesh [Zero-Trust Private Mesh: Tailscale / WireGuard]
        MeshRoute((Encrypted 100.x.y.z WireGuard Tunnel))
    end

    subgraph WorkerFleet [Distributed Heterogeneous Workers]
        subgraph NodeGPU [Node 1: Dedicated GPU Server]
            Daemon1["factory-worker (tag: gpu, vllm)"]
            LocalGPU["Local vLLM (Qwen-32B)"]
            Worktree1["Git Worktree Sandboxes"]
        end

        subgraph NodeCPU [Node 2: High-Core CPU Build Box]
            Daemon2["factory-worker (tag: cpu, docker)"]
            DockerHarness["Heavy Test Suites (cargo test, pytest)"]
            Worktree2["Git Worktree Sandboxes"]
        end

        subgraph NodeDev [Node 3: Remote Developer Laptop]
            Daemon3["factory-worker (tag: edge)"]
            Worktree3["Git Worktree Sandboxes"]
        end
    end

    Intake --> NATS
    NATS --> StateDB
    NATS <--> MeshRoute
    MeshRoute <--> Daemon1
    MeshRoute <--> Daemon2
    MeshRoute <--> Daemon3
    Intake <--> A2AGateway

    Daemon1 --> LocalGPU
    Daemon1 --> Worktree1
    Daemon2 --> DockerHarness
    Daemon2 --> Worktree2
    Daemon3 --> Worktree3
```

---

## 3. Network Transport: NATS JetStream

### Subject Hierarchy
- `factory.tasks.dispatch.<capability>`: Tasks targeted to specific hardware classes:
  - `factory.tasks.dispatch.gpu`: Requires local VRAM (e.g. high-volume code gen with local vLLM).
  - `factory.tasks.dispatch.cpu`: Requires heavy multithreaded test execution.
  - `factory.tasks.dispatch.any`: General coding tasks.
- `factory.tasks.events.<task_id>`: Streaming stdout/stderr and status transitions published by workers back to the Control Plane.
- `factory.nodes.heartbeat`: Worker health, CPU/RAM utilization, and capability declarations sent every 15 seconds.

### NATS JetStream Stream Definition (`config/nats-stream.json`)
```json
{
  "name": "FACTORY_TASKS",
  "subjects": ["factory.tasks.>"],
  "retention": "workqueue",
  "max_consumers": -1,
  "max_msgs": -1,
  "max_bytes": 1073741824,
  "storage": "file",
  "discard": "old"
}
```

---

## 4. Remote Go Worker Daemon (`cmd/factory-worker/main.go`)

A standalone Go binary (<15MB RAM) that runs on each networked machine:

```go
package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
)

type WorkerConfig struct {
	NodeID       string
	Capabilities []string // e.g. ["gpu", "x86_64"]
	NatsURL      string   // e.g. "nats://100.64.0.1:4222" (Tailscale IP)
}

func main() {
	cfg := loadConfig()

	nc, err := nats.Connect(cfg.NatsURL)
	if err != nil {
		log.Fatalf("Failed to connect to NATS mesh: %v", err)
	}
	defer nc.Close()

	js, err := jetstream.New(nc)
	if err != nil {
		log.Fatalf("Failed to initialize JetStream: %v", err)
	}

	// Start background heartbeat loop
	go startHeartbeat(nc, cfg.NodeID, cfg.Capabilities)

	// Pull tasks matching node capabilities
	consumer, err := js.CreateOrUpdateConsumer(context.Background(), "FACTORY_TASKS", jetstream.ConsumerConfig{
		Durable:       fmt.Sprintf("worker-%s", cfg.NodeID),
		FilterSubject: fmt.Sprintf("factory.tasks.dispatch.%s", cfg.Capabilities[0]),
	})
	if err != nil {
		log.Fatalf("Failed to create consumer: %v", err)
	}

	log.Printf("[Worker %s] Listening for tasks over mesh...", cfg.NodeID)
	for {
		msgs, err := consumer.Fetch(1, jetstream.FetchMaxWait(10*time.Second))
		if err != nil {
			continue
		}
		for msg := range msgs.Messages() {
			processTask(msg)
			msg.Ack()
		}
	}
}
```

---

## 5. Acceptance Criteria for Phase 6

1. Workers on separate Tailscale nodes connect to the NATS JetStream broker via private IPs.
2. Tasks dispatch to workers matching capability tags (`gpu`, `cpu`).
3. If a worker goes offline mid-task, JetStream detects the lease expiration and re-dispatches the work order to an available node.
4. All logs and trace spans stream back to the primary Bubble Tea TUI and SolidJS dashboard in real time.
