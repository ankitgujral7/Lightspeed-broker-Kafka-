# Lightspeed Broker

A high-throughput, low-latency distributed commit log and message broker built from scratch in Go. 

Instead of relying on heavy text-based protocols (like HTTP/JSON) or traditional database engines, **Lightspeed Broker** utilizes a raw binary wire protocol and a performance-optimized sequential storage engine modeled directly after core architectural patterns found in Apache Kafka.

<pre>
       +------------------+
       |  Producer Client |
       +--------+---------+
                |
                | (Raw TCP Wire Protocol)
                v
       +------------------+
       |   TCP Listener   |  <--- Spawns Goroutine per Client
       +--------+---------+
                |
                v
       +------------------+
       |  Storage Engine  |
       +---+----------+---+
           |          |
           v          v
     +-----------+ +-----------+
     | .log File | | .index    | (Sequential Append-Only)
     | (Data)    | | (Offsets) | (Fast O(1) Seek Pointer)
     +-----------+ +-----------+
</pre>

## 🚀 Architectural Highlights

* **Custom Binary Wire Protocol:** Implements deterministic binary framing over raw TCP sockets to eliminate serialization overhead and packet parsing ambiguity.
* **Sequential Append-Only Log:** Leverages sequential disk I/O semantics to write messages at hardware boundaries, bypassing random-access search latency.
* **Sparse Indexing (O(1) Lookups):** Generates parallel companion `.index` files to map discrete data offsets directly to their physical byte locations, allowing high-speed target file seeking.
* **Dynamic Segment Allocation:** Automatically monitors active storage limits and dynamically handles log segment rolling, index pairing, and directory routing.

---

## 🛠️ The Protocol Blueprint

### 1. Network Frame Design
Every network packet begins with a **1-Byte Command Indicator**:
* `0x01` -> **PRODUCE:** Instructs the broker to ingest and commit incoming payloads.
* `0x02` -> **CONSUME:** Instructs the broker to locate and stream a target offset back down the wire.

### 2. Message Framing Layout
To prevent data corruption and allow predictable reads, messages are packed on disk and over the wire using fixed-width sizing:

```text
+-------------------+----------------------+--------------------------+
|  Offset (8 Bytes) | Payload Size (4 B)   |   Payload Data (N Bytes) |
|      int64        |        int32         |          string          |
+-------------------+----------------------+--------------------------+
```
Plaintext
lightspeed-broker/
├── main.go               # Core Broker Engine (TCP Server + Storage)
├── producer_client.go    # Client utility to stream binary produce packets
├── consumer_client.go    # Client utility to target and stream records back
├── go.mod                # Project module manifest


## ⚡ Getting Started
Prerequisites
Go (Golang) 1.18 or higher installed locally.

1. Initialize the Workspace

```
Bash
mkdir lightspeed-broker
```
cd lightspeed-broker

2. Run the Broker Server
Boot the storage foundation and initialize the background daemon TCP listener on port 8080:
```
Bash
go run main.go
```
3. Run the Producer (Terminal 2)
In a separate terminal window, execute the producer script to serialize and inject structured payloads across the network interface:
```
Bash
go run producer_client.go
```
4. Run the Consumer (Terminal 3)
In another terminal window, spin up the consumer connection to test targeted, non-linear index seeks over the wire:
```
Bash
go run consumer_client.go
```
🎯 Verification Framework
When the system crosses its maximum threshold boundaries, the dynamic segmentation engine triggers a rolling log cycle. The filesystem will automatically create cleanly isolated segment pairs.