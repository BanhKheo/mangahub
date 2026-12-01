package cli

import (
	"encoding/json"
	"errors"
	"net"
	"time"

	"mangahub/pkg/models"
)

// udpClient talks to the notification server.
type udpClient struct {
	conn *net.UDPConn
}

func dialUDP(cfg cliConfig) (*udpClient, error) {
	addr, err := net.ResolveUDPAddr("udp", cfg.UDPAddr)
	if err != nil {
		return nil, err
	}
	conn, err := net.DialUDP("udp", nil, addr)
	if err != nil {
		return nil, err
	}
	return &udpClient{conn: conn}, nil
}

func (c *udpClient) send(v any) error {
	data, _ := json.Marshal(v)
	_, err := c.conn.Write(data)
	return err
}

// read waits up to wait (0 = forever) for one datagram.
func (c *udpClient) read(wait time.Duration) (string, []byte, error) {
	if wait > 0 {
		c.conn.SetReadDeadline(time.Now().Add(wait))
	} else {
		c.conn.SetReadDeadline(time.Time{})
	}
	buf := make([]byte, 2048)
	n, err := c.conn.Read(buf)
	if err != nil {
		return "", nil, err
	}
	var env models.Envelope
	if err := json.Unmarshal(buf[:n], &env); err != nil {
		return "", nil, err
	}
	return env.Type, buf[:n], nil
}

// register sends the registration, retrying because datagrams can get lost.
func (c *udpClient) register(token string, all bool) (string, error) {
	for attempt := 1; attempt <= 3; attempt++ {
		if err := c.send(models.NotifyRequest{Type: models.NotifyRegister, Token: token, All: all}); err != nil {
			return "", err
		}
		typ, data, err := c.read(2 * time.Second)
		if err != nil {
			continue // lost, or the server is not there yet
		}
		var r models.Reply
		json.Unmarshal(data, &r)
		switch typ {
		case models.NotifyRegistered:
			return r.Message, nil
		case models.NotifyError:
			return "", errors.New(r.Message)
		}
	}
	return "", withHint(errors.New("no answer from the UDP notification server"), "Is the server running? Start it with: mangahub server start")
}
