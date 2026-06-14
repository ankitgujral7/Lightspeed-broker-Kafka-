package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"net"
)

func main() {
	// 1. Dial into our running Lightspeed Broker
	conn, err := net.Dial("tcp", "127.0.0.1:8080")
	if err != nil {
		fmt.Println("Error connecting to broker:", err)
		return
	}
	defer conn.Close()

	// 2. Prepare our payload
	var commandType byte = 1 // 1 = PRODUCE
	var targetOffset int64 = 5
	message := "Hello over the wire cluster!"
	messageBytes := []byte(message)
	messageSize := int32(len(messageBytes))

	// 3. Assemble our network binary frame
	buf := new(bytes.Buffer)
	buf.WriteByte(commandType)                            // Byte 0
	_ = binary.Write(buf, binary.BigEndian, targetOffset) // Bytes 1-8
	_ = binary.Write(buf, binary.BigEndian, messageSize)  // Bytes 9-12
	buf.Write(messageBytes)                               // Bytes 13+

	// 4. Send the binary frame down the socket connection
	_, err = conn.Write(buf.Bytes())
	if err != nil {
		fmt.Println("Error sending packet:", err)
		return
	}

	fmt.Println("🚀 Sent structured binary message to network broker successfully!")
}
