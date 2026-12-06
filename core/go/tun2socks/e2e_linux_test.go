//go:build linux

package tun2socks

import (
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/netip"
	"strconv"
	"testing"
	"time"

	"golang.org/x/sys/unix"
	"gvisor.dev/gvisor/pkg/tcpip"
	"gvisor.dev/gvisor/pkg/tcpip/header"
)

// TestPacketPathReachesSOCKS5 drives a complete IPv4/TCP handshake through the
// engine over a socketpair and verifies that gVisor opens a SOCKS5 CONNECT for
// the destination. It exercises the TUN reader, the userspace network stack,
// the TCP handler, and the SOCKS5 client without requiring CAP_NET_ADMIN.
func TestPacketPathReachesSOCKS5(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	observed := make(chan string, 1)
	serverErr := make(chan error, 1)
	go func() {
		serverErr <- serveOneSOCKS5(ln, observed)
	}()

	fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_DGRAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fds[1])

	engine, err := Start(Config{
		FD:        fds[0],
		MTU:       1500,
		SOCKSAddr: ln.Addr().String(),
	})
	if err != nil {
		unix.Close(fds[0])
		t.Fatalf("Start: %v", err)
	}
	defer engine.Stop()

	const (
		clientPort = 40123
		serverPort = 80
		clientISN  = 1000
	)
	syn := buildTCPPacket(
		netip.MustParseAddr("10.0.0.2"),
		netip.MustParseAddr("1.1.1.1"),
		clientPort,
		serverPort,
		clientISN,
		0,
		header.TCPFlagSyn,
	)
	if _, err := unix.Write(fds[1], syn); err != nil {
		t.Fatalf("write SYN: %v", err)
	}

	timeout := time.Now().Add(10 * time.Second)
	synAck, err := readPacket(fds[1], timeout)
	if err != nil {
		t.Fatalf("read SYN-ACK: %v", err)
	}
	serverISN, err := validateSYNACK(synAck, clientPort, serverPort, clientISN)
	if err != nil {
		t.Fatalf("SYN-ACK: %v", err)
	}

	ack := buildTCPPacket(
		netip.MustParseAddr("10.0.0.2"),
		netip.MustParseAddr("1.1.1.1"),
		clientPort,
		serverPort,
		clientISN+1,
		serverISN+1,
		header.TCPFlagAck,
	)
	if _, err := unix.Write(fds[1], ack); err != nil {
		t.Fatalf("write ACK: %v", err)
	}

	select {
	case destination := <-observed:
		if destination != "1.1.1.1:80" {
			t.Fatalf("SOCKS5 destination = %q, want 1.1.1.1:80", destination)
		}
	case err := <-serverErr:
		t.Fatalf("SOCKS5 server: %v", err)
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting for a SOCKS5 CONNECT")
	}
}

// TestUDPPacketPathReachesSOCKS5 drives an IPv4/UDP datagram through the
// engine and verifies the SOCKS5 UDP ASSOCIATE relay and return path.
func TestUDPPacketPathReachesSOCKS5(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	observed := make(chan string, 1)
	serverErr := make(chan error, 1)
	go func() {
		serverErr <- serveOneSOCKSUDP(ln, observed)
	}()

	fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_DGRAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fds[1])

	engine, err := Start(Config{
		FD:        fds[0],
		MTU:       1500,
		SOCKSAddr: ln.Addr().String(),
	})
	if err != nil {
		unix.Close(fds[0])
		t.Fatalf("Start: %v", err)
	}
	defer engine.Stop()

	const (
		clientPort = 40124
		serverPort = 53
	)
	packet := buildUDPPacket(
		netip.MustParseAddr("10.0.0.2"),
		netip.MustParseAddr("1.1.1.1"),
		clientPort,
		serverPort,
		[]byte("ping"),
	)
	if _, err := unix.Write(fds[1], packet); err != nil {
		t.Fatalf("write UDP packet: %v", err)
	}

	response, err := readPacket(fds[1], time.Now().Add(10*time.Second))
	if err != nil {
		t.Fatalf("read UDP response: %v", err)
	}
	ip := header.IPv4(response)
	if ip.Protocol() != uint8(header.UDPProtocolNumber) {
		t.Fatalf("response protocol = %d, want UDP", ip.Protocol())
	}
	udp := header.UDP(ip.Payload())
	if got := udp.SourcePort(); got != serverPort {
		t.Fatalf("response source port = %d, want %d", got, serverPort)
	}
	if got := udp.DestinationPort(); got != clientPort {
		t.Fatalf("response destination port = %d, want %d", got, clientPort)
	}
	if got := string(udp.Payload()); got != "pong" {
		t.Fatalf("response payload = %q, want %q", got, "pong")
	}

	select {
	case destination := <-observed:
		if destination != "1.1.1.1:53" {
			t.Fatalf("SOCKS5 destination = %q, want 1.1.1.1:53", destination)
		}
	case err := <-serverErr:
		t.Fatalf("SOCKS5 server: %v", err)
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting for a SOCKS5 UDP datagram")
	}
}

func buildUDPPacket(
	src, dst netip.Addr,
	srcPort, dstPort uint16,
	payload []byte,
) []byte {
	totalLength := header.IPv4MinimumSize + header.UDPMinimumSize + len(payload)
	packet := make([]byte, totalLength)

	ip := header.IPv4(packet[:header.IPv4MinimumSize])
	ip.Encode(&header.IPv4Fields{
		TotalLength: uint16(totalLength),
		TTL:         64,
		Protocol:    uint8(header.UDPProtocolNumber),
		SrcAddr:     tcpip.AddrFrom4(src.As4()),
		DstAddr:     tcpip.AddrFrom4(dst.As4()),
	})
	ip.SetChecksum(^ip.CalculateChecksum())

	udp := header.UDP(packet[header.IPv4MinimumSize:])
	udp.Encode(&header.UDPFields{
		SrcPort: srcPort,
		DstPort: dstPort,
		Length:  uint16(header.UDPMinimumSize + len(payload)),
	})
	copy(udp.Payload(), payload)

	// An IPv4 UDP checksum of zero means "not computed" (RFC 768).
	return packet
}

func readPacket(fd int, deadline time.Time) ([]byte, error) {
	remaining := time.Until(deadline)
	if remaining <= 0 {
		return nil, fmt.Errorf("deadline exceeded")
	}
	tv := unix.NsecToTimeval(remaining.Nanoseconds())
	if err := unix.SetsockoptTimeval(fd, unix.SOL_SOCKET, unix.SO_RCVTIMEO, &tv); err != nil {
		return nil, err
	}
	buffer := make([]byte, 65535)
	n, err := unix.Read(fd, buffer)
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, io.EOF
	}
	return buffer[:n], nil
}

func validateSYNACK(packet []byte, clientPort, serverPort uint16, clientISN uint32) (uint32, error) {
	if len(packet) < header.IPv4MinimumSize+header.TCPMinimumSize {
		return 0, fmt.Errorf("short packet: %d bytes", len(packet))
	}
	ip := header.IPv4(packet)
	if ip.Protocol() != uint8(header.TCPProtocolNumber) {
		return 0, fmt.Errorf("protocol = %d, want TCP", ip.Protocol())
	}
	tcp := header.TCP(ip.Payload())
	if got := tcp.SourcePort(); got != serverPort {
		return 0, fmt.Errorf("source port = %d, want %d", got, serverPort)
	}
	if got := tcp.DestinationPort(); got != clientPort {
		return 0, fmt.Errorf("destination port = %d, want %d", got, clientPort)
	}
	if flags := tcp.Flags(); flags&header.TCPFlagSyn == 0 || flags&header.TCPFlagAck == 0 {
		return 0, fmt.Errorf("flags = %#x, want SYN|ACK", flags)
	}
	if got := tcp.AckNumber(); got != clientISN+1 {
		return 0, fmt.Errorf("ack = %d, want %d", got, clientISN+1)
	}
	return tcp.SequenceNumber(), nil
}

func buildTCPPacket(
	src, dst netip.Addr,
	srcPort, dstPort uint16,
	seq, ack uint32,
	flags header.TCPFlags,
) []byte {
	const segmentLength = header.TCPMinimumSize
	packet := make([]byte, header.IPv4MinimumSize+segmentLength)

	ip := header.IPv4(packet[:header.IPv4MinimumSize])
	ip.Encode(&header.IPv4Fields{
		TotalLength: uint16(len(packet)),
		TTL:         64,
		Protocol:    uint8(header.TCPProtocolNumber),
		SrcAddr:     tcpip.AddrFrom4(src.As4()),
		DstAddr:     tcpip.AddrFrom4(dst.As4()),
	})
	ip.SetChecksum(^ip.CalculateChecksum())

	tcp := header.TCP(packet[header.IPv4MinimumSize:])
	tcp.Encode(&header.TCPFields{
		SrcPort:    srcPort,
		DstPort:    dstPort,
		SeqNum:     seq,
		AckNum:     ack,
		DataOffset: header.TCPMinimumSize,
		Flags:      flags,
		WindowSize: 65535,
	})
	xsum := header.PseudoHeaderChecksum(
		header.TCPProtocolNumber,
		ip.SourceAddress(),
		ip.DestinationAddress(),
		segmentLength,
	)
	tcp.SetChecksum(^tcp.CalculateChecksum(xsum))

	return packet
}

// serveOneSOCKSUDP accepts one client, completes an RFC 1928 UDP ASSOCIATE
// handshake, and answers the first datagram with a fixed "pong" payload.
func serveOneSOCKSUDP(ln net.Listener, observed chan<- string) error {
	conn, err := ln.Accept()
	if err != nil {
		return err
	}
	defer conn.Close()

	if err := conn.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
		return err
	}

	greeting := make([]byte, 2)
	if _, err := io.ReadFull(conn, greeting); err != nil {
		return fmt.Errorf("read greeting: %w", err)
	}
	if greeting[0] != 5 {
		return fmt.Errorf("SOCKS version = %d, want 5", greeting[0])
	}
	methods := make([]byte, int(greeting[1]))
	if _, err := io.ReadFull(conn, methods); err != nil {
		return fmt.Errorf("read methods: %w", err)
	}
	if _, err := conn.Write([]byte{5, 0}); err != nil {
		return fmt.Errorf("write method: %w", err)
	}

	request := make([]byte, 4)
	if _, err := io.ReadFull(conn, request); err != nil {
		return fmt.Errorf("read request: %w", err)
	}
	if request[0] != 5 || request[1] != 3 {
		return fmt.Errorf("unexpected request %v, want UDP ASSOCIATE", request[:2])
	}
	if _, _, err := readSOCKSAddr(conn, request[3]); err != nil {
		return err
	}

	relay, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		return fmt.Errorf("listen UDP relay: %w", err)
	}
	defer relay.Close()

	local := relay.LocalAddr().(*net.UDPAddr)
	reply := []byte{5, 0, 0, 1, 127, 0, 0, 1, byte(local.Port >> 8), byte(local.Port)}
	if _, err := conn.Write(reply); err != nil {
		return fmt.Errorf("write reply: %w", err)
	}

	buffer := make([]byte, 65535)
	n, client, err := relay.ReadFromUDP(buffer)
	if err != nil {
		return fmt.Errorf("read UDP datagram: %w", err)
	}
	destination, _, err := decodeSOCKSUDP(buffer[:n])
	if err != nil {
		return err
	}
	observed <- destination

	// Pretend the destination host answered. The header source address is the
	// address gVisor expects for the return flow.
	response := []byte{0, 0, 0, 1, 1, 1, 1, 1, 0, 53}
	response = append(response, []byte("pong")...)
	if _, err := relay.WriteToUDP(response, client); err != nil {
		return fmt.Errorf("write UDP response: %w", err)
	}

	if err := conn.SetDeadline(time.Time{}); err != nil {
		return err
	}
	_, _ = io.Copy(io.Discard, conn)
	return nil
}

func readSOCKSAddr(r io.Reader, atyp byte) (string, uint16, error) {
	var host string
	switch atyp {
	case 1:
		address := make([]byte, 4)
		if _, err := io.ReadFull(r, address); err != nil {
			return "", 0, fmt.Errorf("read IPv4 address: %w", err)
		}
		host = net.IP(address).String()
	case 3:
		length := make([]byte, 1)
		if _, err := io.ReadFull(r, length); err != nil {
			return "", 0, fmt.Errorf("read host length: %w", err)
		}
		address := make([]byte, int(length[0]))
		if _, err := io.ReadFull(r, address); err != nil {
			return "", 0, fmt.Errorf("read host: %w", err)
		}
		host = string(address)
	case 4:
		address := make([]byte, 16)
		if _, err := io.ReadFull(r, address); err != nil {
			return "", 0, fmt.Errorf("read IPv6 address: %w", err)
		}
		host = net.IP(address).String()
	default:
		return "", 0, fmt.Errorf("unsupported address type %d", atyp)
	}

	portBytes := make([]byte, 2)
	if _, err := io.ReadFull(r, portBytes); err != nil {
		return "", 0, fmt.Errorf("read port: %w", err)
	}
	return host, binary.BigEndian.Uint16(portBytes), nil
}

func decodeSOCKSUDP(packet []byte) (string, []byte, error) {
	if len(packet) < 4 {
		return "", nil, fmt.Errorf("short SOCKS5 UDP packet: %d bytes", len(packet))
	}
	if packet[0] != 0 || packet[1] != 0 || packet[2] != 0 {
		return "", nil, fmt.Errorf("unsupported SOCKS5 UDP header %v", packet[:3])
	}

	offset := 4
	var host string
	switch packet[3] {
	case 1:
		if len(packet) < offset+4+2 {
			return "", nil, fmt.Errorf("short SOCKS5 UDP IPv4 address")
		}
		host = net.IP(packet[offset : offset+4]).String()
		offset += 4
	case 3:
		if len(packet) < offset+1 {
			return "", nil, fmt.Errorf("short SOCKS5 UDP host length")
		}
		length := int(packet[offset])
		offset++
		if len(packet) < offset+length+2 {
			return "", nil, fmt.Errorf("short SOCKS5 UDP host")
		}
		host = string(packet[offset : offset+length])
		offset += length
	case 4:
		if len(packet) < offset+16+2 {
			return "", nil, fmt.Errorf("short SOCKS5 UDP IPv6 address")
		}
		host = net.IP(packet[offset : offset+16]).String()
		offset += 16
	default:
		return "", nil, fmt.Errorf("unsupported address type %d", packet[3])
	}

	port := binary.BigEndian.Uint16(packet[offset : offset+2])
	offset += 2
	return net.JoinHostPort(host, strconv.Itoa(int(port))), packet[offset:], nil
}

// serveOneSOCKS5 accepts one client, completes the RFC 1928 method and CONNECT
// handshake, and reports the requested destination. It then drains the
// connection until the engine closes it.
func serveOneSOCKS5(ln net.Listener, observed chan<- string) error {
	conn, err := ln.Accept()
	if err != nil {
		return err
	}
	defer conn.Close()

	if err := conn.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
		return err
	}

	greeting := make([]byte, 2)
	if _, err := io.ReadFull(conn, greeting); err != nil {
		return fmt.Errorf("read greeting: %w", err)
	}
	if greeting[0] != 5 {
		return fmt.Errorf("SOCKS version = %d, want 5", greeting[0])
	}
	methods := make([]byte, int(greeting[1]))
	if _, err := io.ReadFull(conn, methods); err != nil {
		return fmt.Errorf("read methods: %w", err)
	}
	if _, err := conn.Write([]byte{5, 0}); err != nil {
		return fmt.Errorf("write method: %w", err)
	}

	request := make([]byte, 4)
	if _, err := io.ReadFull(conn, request); err != nil {
		return fmt.Errorf("read request: %w", err)
	}
	if request[0] != 5 || request[1] != 1 {
		return fmt.Errorf("unexpected request %v", request[:2])
	}

	var host string
	switch request[3] {
	case 1:
		address := make([]byte, 4)
		if _, err := io.ReadFull(conn, address); err != nil {
			return fmt.Errorf("read IPv4 address: %w", err)
		}
		host = net.IP(address).String()
	case 3:
		length := make([]byte, 1)
		if _, err := io.ReadFull(conn, length); err != nil {
			return fmt.Errorf("read host length: %w", err)
		}
		address := make([]byte, int(length[0]))
		if _, err := io.ReadFull(conn, address); err != nil {
			return fmt.Errorf("read host: %w", err)
		}
		host = string(address)
	case 4:
		address := make([]byte, 16)
		if _, err := io.ReadFull(conn, address); err != nil {
			return fmt.Errorf("read IPv6 address: %w", err)
		}
		host = net.IP(address).String()
	default:
		return fmt.Errorf("unsupported address type %d", request[3])
	}

	portBytes := make([]byte, 2)
	if _, err := io.ReadFull(conn, portBytes); err != nil {
		return fmt.Errorf("read port: %w", err)
	}
	port := binary.BigEndian.Uint16(portBytes)
	observed <- net.JoinHostPort(host, strconv.Itoa(int(port)))

	if _, err := conn.Write([]byte{5, 0, 0, 1, 0, 0, 0, 0, 0, 0}); err != nil {
		return fmt.Errorf("write reply: %w", err)
	}
	if err := conn.SetDeadline(time.Time{}); err != nil {
		return err
	}
	_, _ = io.Copy(io.Discard, conn)
	return nil
}
