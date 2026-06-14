package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const maxSegmentSize int64 = 100

var currentLogFile = "0000000000.log"
var currentIndexFile = "0000000000.index"

func AppendWithIndex(offset int64, payload string) error {
	// 1. Rollover logic for both Log and Index files
	fileInfo, err := os.Stat(currentLogFile)
	if err == nil && fileInfo.Size() >= maxSegmentSize {
		currentLogFile = fmt.Sprintf("%010d.log", offset)
		currentIndexFile = fmt.Sprintf("%010d.index", offset)
		fmt.Printf("\n--- Rolling over to segment & index: %010d ---\n", offset)
	}

	// 2. Open the Log file to find out its current size BEFORE writing.
	// This size is the exact byte position where our new message will begin!
	logFile, err := os.OpenFile(currentLogFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return err
	}
	defer logFile.Close()

	logInfo, _ := logFile.Stat()
	bytePosition := logInfo.Size() // This is our pointer/index value

	// 3. Assemble and write the full message to the Log file
	payloadBytes := []byte(payload)
	payloadSize := int32(len(payloadBytes))

	buf := new(bytes.Buffer)
	_ = binary.Write(buf, binary.BigEndian, offset)
	_ = binary.Write(buf, binary.BigEndian, payloadSize)
	_, _ = buf.Write(payloadBytes)
	_, _ = logFile.Write(buf.Bytes())

	// 4. Open the companion Index file and append the mapping
	// mapping: [Offset (8 bytes)] + [Byte Position (8 bytes)]
	indexFile, err := os.OpenFile(currentIndexFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return err
	}
	defer indexFile.Close()

	idxBuf := new(bytes.Buffer)
	_ = binary.Write(idxBuf, binary.BigEndian, offset)
	_ = binary.Write(idxBuf, binary.BigEndian, bytePosition)
	_, _ = indexFile.Write(idxBuf.Bytes())

	fmt.Printf("Saved Offset %d to Log (Pos %d) and updated Index.\n", offset, bytePosition)
	return nil
}

func readMessageAtOffset(targetOffset int64, targetIndexFile string, targetLogFile string) (string, error) {
	idxFile, err := os.Open(targetIndexFile)
	if err != nil {
		return "", err
	}
	defer idxFile.Close()

	var bytePosition int64 = -1
	for {
		var offset int64
		var pos int64

		err := binary.Read(idxFile, binary.BigEndian, &offset)
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", err
		}
		_ = binary.Read(idxFile, binary.BigEndian, &pos)

		if offset == targetOffset {
			bytePosition = pos
			break
		}
	}

	if bytePosition == -1 {
		return "", fmt.Errorf("offset %d not found in index", targetOffset)
	}

	logFile, err := os.Open(targetLogFile)
	if err != nil {
		return "", err
	}
	defer logFile.Close()

	_, _ = logFile.Seek(bytePosition, 0)

	var actualOffset int64
	var payloadSize int32
	if err := binary.Read(logFile, binary.BigEndian, &actualOffset); err != nil {
		return "", err
	}
	if err := binary.Read(logFile, binary.BigEndian, &payloadSize); err != nil {
		return "", err
	}

	payloadBuffer := make([]byte, payloadSize)
	if _, err := io.ReadFull(logFile, payloadBuffer); err != nil {
		return "", err
	}

	return string(payloadBuffer), nil
}

// ReadSpecificMessage uses the index file to jump directly to a targeted message without scanning the whole file
func ReadSpecificMessage(targetOffset int64, targetIndexFile string, targetLogFile string) {
	message, err := readMessageAtOffset(targetOffset, targetIndexFile, targetLogFile)
	if err != nil {
		fmt.Println("ReadSpecificMessage error:", err)
		return
	}

	fmt.Printf("\n🎯 Rocket Lookup Success! Found Message at Offset %d: %s\n", targetOffset, message)
}

func findSegmentForOffset(targetOffset int64) (string, string, error) {
	indexFiles, err := filepath.Glob("*.index")
	if err != nil {
		return "", "", err
	}
	sort.Strings(indexFiles)

	for _, indexFile := range indexFiles {
		idxFile, err := os.Open(indexFile)
		if err != nil {
			continue
		}

		found := false
		for {
			var offset int64
			var pos int64

			err := binary.Read(idxFile, binary.BigEndian, &offset)
			if err == io.EOF {
				break
			}
			if err != nil {
				_ = idxFile.Close()
				return "", "", err
			}
			_ = binary.Read(idxFile, binary.BigEndian, &pos)

			if offset == targetOffset {
				found = true
				break
			}
		}

		_ = idxFile.Close()
		if found {
			logFile := strings.TrimSuffix(indexFile, ".index") + ".log"
			return indexFile, logFile, nil
		}
	}

	return "", "", fmt.Errorf("offset %d not found in any segment", targetOffset)
}

func StartServer() {
	// Listen on all network interfaces on port 8080
	listener, err := net.Listen("tcp", "127.0.0.1:8080")
	if err != nil {
		fmt.Println("Error starting TCP server:", err)
		os.Exit(1)
	}
	defer listener.Close()

	fmt.Println("🚀 Lightspeed Broker is live and listening on 127.0.0.1:8080...")

	for {
		// Accept blocks until a client connects to the server
		conn, err := listener.Accept()
		if err != nil {
			fmt.Println("Error accepting connection:", err)
			continue
		}

		fmt.Printf("📦 New client connected from: %s\n", conn.RemoteAddr().String())

		// Spin up a concurrent Goroutine to handle this client.
		// This keeps the loop free to instantly accept the next client!
		go handleClient(conn)
	}
}

// handleClient will manage the lifecycle of a single connected application
func handleClient(conn net.Conn) {
	defer conn.Close()

	// 1. Read the very first byte to determine the Command Type
	cmdBuffer := make([]byte, 1)
	_, err := conn.Read(cmdBuffer)
	if err != nil {
		return
	}
	command := cmdBuffer[0]

	// 2. Route the connection based on the client's goal
	switch command {
	case 1: // PRODUCE MODE
		fmt.Println("📥 Client requested: PRODUCE")

		// Read the Offset (8 bytes) directly from the network socket
		var offset int64
		err = binary.Read(conn, binary.BigEndian, &offset)
		if err != nil {
			fmt.Println("Failed to read offset from network:", err)
			return
		}

		// Read the Payload Size (4 bytes) from the network socket
		var payloadSize int32
		err = binary.Read(conn, binary.BigEndian, &payloadSize)
		if err != nil {
			return
		}

		// Read the actual message text based on the size we just read
		payloadBuffer := make([]byte, payloadSize)
		_, err = io.ReadFull(conn, payloadBuffer) // ReadFull ensures we don't get partial text
		if err != nil {
			return
		}

		// Save it to our local disk storage engine that we built in Step 3!
		messageString := string(payloadBuffer)
		err = AppendWithIndex(offset, messageString)
		if err != nil {
			fmt.Println("Storage Engine Error:", err)
			return
		}
		fmt.Printf("✅ Network Message Stored: [Offset %d] %s\n", offset, messageString)

	case 2: // CONSUME MODE
		fmt.Println("📤 Client requested: CONSUME")

		// 1. Read the target offset the client wants to fetch (8 bytes)
		var targetOffset int64
		err = binary.Read(conn, binary.BigEndian, &targetOffset)
		if err != nil {
			fmt.Println("Failed to read target offset from consumer:", err)
			return
		}
		fmt.Printf("🔍 Consumer is looking for Offset: %d\n", targetOffset)

		// 2. Dynamically locate the segment that contains this offset.
		targetIndexFile, targetLogFile, err := findSegmentForOffset(targetOffset)
		if err != nil {
			_, _ = conn.Write([]byte{0x00})
			fmt.Println("Segment lookup failed:", err)
			return
		}

		message, err := readMessageAtOffset(targetOffset, targetIndexFile, targetLogFile)
		if err != nil {
			_, _ = conn.Write([]byte{0x00})
			fmt.Println("Consume lookup failed:", err)
			return
		}

		payloadBuffer := []byte(message)
		payloadSize := int32(len(payloadBuffer))

		// 5. Stream the data back to the consumer client over the network connection!
		// Frame protocol format: [Success Status Byte (0x01)] + [Payload Size (4 bytes)] + [The Message Text]
		buf := new(bytes.Buffer)
		buf.WriteByte(0x01) // Status code 1 = Success
		_ = binary.Write(buf, binary.BigEndian, payloadSize)
		buf.Write(payloadBuffer)

		_, err = conn.Write(buf.Bytes())
		if err != nil {
			fmt.Println("Error streaming data back to client:", err)
			return
		}
		fmt.Printf("✨ Successfully streamed Offset %d back to network consumer.\n", targetOffset)

	default:
		fmt.Printf("❌ Unknown network command received: %d\n", command)
	}
}

func main() {
	// 1. Clean up environment files from previous runs
	os.Remove("0000000000.log")
	os.Remove("0000000000.index")
	os.Remove("0000000003.log")
	os.Remove("0000000003.index")

	// 2. Run our quick local persistence test first
	fmt.Println("--- Running Storage Engine Baseline Test ---")
	_ = AppendWithIndex(0, "Event Alpha")
	_ = AppendWithIndex(1, "Event Beta")
	_ = AppendWithIndex(2, "Event Gamma")
	_ = AppendWithIndex(3, "Event Delta")
	_ = AppendWithIndex(4, "Event Epsilon")

	ReadSpecificMessage(1, "0000000000.index", "0000000000.log")
	ReadSpecificMessage(4, "0000000000.index", "0000000000.log")

	fmt.Println("\n------------------------------------------------")

	// 3. Kick off the networking tier!
	// This function contains an infinite loop, so your program will remain active.
	StartServer()
}
