package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"net"
)

func main() {
	// 1. Connect to the Lightspeed Broker
	conn, err := net.Dial("tcp", "127.0.0.1:8080")
	if err != nil {
		fmt.Println("Error connecting to broker:", err)
		return
	}
	defer conn.Close()

	// 2. Prepare request packet: Command 2 (Consume) + the stored broker offset
	var commandType byte = 2
	var targetOffset int64 = 5 // The sample message currently stored by producer_client.go

	buf := new(bytes.Buffer)
	buf.WriteByte(commandType)
	_ = binary.Write(buf, binary.BigEndian, targetOffset)

	// Send the request down the pipe
	_, _ = conn.Write(buf.Bytes())

	// 3. Read the broker's response status byte
	statusBuffer := make([]byte, 1)
	_, err = conn.Read(statusBuffer)
	if err != nil || statusBuffer[0] == 0x00 {
		fmt.Println("Broker reported an error or offset not found.")
		return
	}

	// 4. Read the incoming payload size (4 bytes)
	var payloadSize int32
	_ = binary.Read(conn, binary.BigEndian, &payloadSize)

	// 5. Read the actual text message
	payloadBuffer := make([]byte, payloadSize)
	_, _ = conn.Read(payloadBuffer)

	fmt.Printf("\n🎉 Network Consume Success! Received Message from Server:\n👉 %s\n\n", string(payloadBuffer))
}
