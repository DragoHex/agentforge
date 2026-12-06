# Phase 5: Distributed Multi-Node Transport & Mesh Fleet (Deferred)

Technical specification for Phase 5: scaling the software factory from a single workstation to multiple networked physical machines (GPU boxes, CPU build runners, and remote developer laptops) using an encrypted Tailscale mesh and a lightweight NATS JetStream message bus.

> **Status**: **Deferred**. Execution in Phases 1–3 runs entirely on a single machine. Phase 5 activates when horizontal scaling across multiple physical nodes is required.

---

## 1. Phase Objectives & Boundaries

- **Transport Mesh**: Connect distributed physical machines securely without public port-forwarding or public IP exposure.
- **Message Broker**: Deploy **NATS JetStream** for durable, low-latency task queueing, worker heartbeats, and log streaming.
- **Worker Daemon**: Single static Go binary (`factory-worker`) running as a systemd service on remote machines.
- **Fault Tolerance**: Automatic worker heartbeats and leases. If a worker drops network connection, uncompleted tasks immediately requeue to healthy nodes.

---

## 2. Distributed Fleet Topology

```mermaid
flowchart TD
    subgraph ControlPlane [Control Plane: Primary Server / Head Node]
        Intake["Issue Intake & Task Scheduler"]
        NATS["NATS JetStream Broker (:4222)"]
        StateDB[(Central PostgreSQL / SQLite)]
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

	js, _ := jetstream.New(nc)
	ctx := context.Background()

	// Consume from durable work queue matching node capability
	consumer, _ := js.CreateOrUpdateConsumer(ctx, "FACTORY_TASKS", jetstream.ConsumerConfig{
		Durable:       fmt.Sprintf("worker-%s", cfg.NodeID),
		FilterSubject: fmt.Sprintf("factory.tasks.dispatch.%s", cfg.Capabilities[0]),
		AckPolicy:     jetstream.AckExplicitPolicy,
		AckWait:       180 * time.Second, // Max time before task requeues
	})

	log.Printf("[Worker %s] Listening for tasks over mesh...", cfg.NodeID)

	for {
		msgs, err := consumer.Fetch(1, jetstream.FetchMaxWait(10*time.Second))
		if err != nil {
			continue
		}

		for msg := range msgs.Messages() {
			processTask(ctx, nc, msg)
		}
	}
}
```

### Heartbeat & Auto-Requeue Mechanism
1. Worker sends heartbeat message to `factory.nodes.heartbeat` every 15 seconds.
2. While executing a task, worker periodically extends the NATS task lease (`msg.InProgress()`).
3. If the worker crashes, loses power, or disconnects from the Tailscale mesh:
   - The lease expires after `AckWait` (180s).
   - NATS automatically re-delivers the task to another active worker with matching capabilities.
   - Zero work is permanently lost.

---

## 5. Overlay Mesh Configuration (Tailscale)

1. **Install Tailscale on Head Node and all Workers**:
   ```bash
   curl -fsSL https://tailscale.com/install.sh | sh
   sudo tailscale up --accept-routes
   ```
2. **Access Control (ACL) Policy (`tailscale.json`)**:
   Ensure worker nodes can only reach port 4222 (NATS) on the head node:
   ```json
   {
     "acls": [
       {"action": "accept", "src": ["tag:factory-worker"], "dst": ["tag:factory-head:4222"]}
     ]
   }
   ```
3. Workers connect directly over the Tailscale IP (`100.x.y.z:4222`) with end-to-end WireGuard encryption and zero port-forwarding on local routers.

---

## 6. Acceptance Criteria for Phase 5

1. Head node runs NATS JetStream server listening on the Tailscale network interface.
2. `factory-worker` daemon starts on a separate machine, connects to NATS, and successfully registers its capability tags.
3. Submitting a task tagged `gpu` dispatches exclusively to the GPU node; submitting `cpu` dispatches to the build node.
4. Pulling the network cable on a running worker triggers an automatic lease timeout and re-queues the task to an alternative node without human intervention.
5. All task logs stream back in real time to the primary SolidJS dashboard and Bubble Tea TUI.
