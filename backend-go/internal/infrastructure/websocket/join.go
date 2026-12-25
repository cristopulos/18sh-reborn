package websocket

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"

	"18sh-backend/internal/domain/board"

	"rsc.io/qr"
)

// JoinInfo tells players how to open a game on their own device.
type JoinInfo struct {
	URL string `json:"url"`
	// QR holds the code's rows, "1" for a dark module.
	QR []string `json:"qr"`
	// Warning says why the link would not work, if that is known.
	Warning string `json:"warning,omitempty"`
}

// Join returns the link for a game: its map, or the dashboard for a variant
// without one. While the TUI has the game open the map link names no game, so
// it keeps working for later ones.
func (h *Hub) Join(gameName, variant string) (JoinInfo, error) {
	path := "/?game=" + url.QueryEscape(gameName)
	if board.For(variant) != nil {
		path = "/map"
		if h.currentGame() != gameName {
			path += "?game=" + url.QueryEscape(gameName)
		}
	}
	info := JoinInfo{}
	ip := lanAddress()
	if ip == "" {
		ip = "localhost"
		info.Warning = "This computer is not on a local network"
	} else if !h.HasPages() {
		info.Warning = "The web pages are not built (run: npm run build in frontend/)"
	}
	info.URL = fmt.Sprintf("http://%s:%d%s", ip, h.Port, path)

	code, err := qr.Encode(info.URL, qr.M)
	if err != nil {
		return info, err
	}
	for y := 0; y < code.Size; y++ {
		row := make([]byte, code.Size)
		for x := range row {
			row[x] = '0'
			if code.Black(x, y) {
				row[x] = '1'
			}
		}
		info.QR = append(info.QR, string(row))
	}
	return info, nil
}

// HasPages reports whether the built web pages are available.
func (h *Hub) HasPages() bool {
	if h.WebDir == "" {
		return false
	}
	_, err := os.Stat(filepath.Join(h.WebDir, "index.html"))
	return err == nil
}

func (h *Hub) currentGame() string {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.current
}

// setCurrent records the game open in the TUI ("" for none). Pages following
// it are disconnected on a change; they reconnect to the new game.
func (h *Hub) setCurrent(gameName string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.current == gameName {
		return
	}
	h.current = gameName
	for client := range h.clients {
		if client.following {
			close(client.send)
			delete(h.clients, client)
		}
	}
}

func (c *Client) handleJoin() {
	state, err := c.hub.repo.Load(c.gameName)
	variant := ""
	if err == nil {
		variant = state.GameVariant
	}
	info, err := c.hub.Join(c.gameName, variant)
	if err != nil {
		info.Warning = err.Error()
	}
	c.hub.enqueue(broadcastMsg{client: c, data: encode("join", info)})
}

// lanAddress returns this computer's address on the home network, or "".
func lanAddress() string {
	// Connecting UDP sends nothing; it only asks which interface is used.
	if conn, err := net.Dial("udp4", "192.0.2.1:9"); err == nil {
		ip := conn.LocalAddr().(*net.UDPAddr).IP
		conn.Close()
		if ip.IsPrivate() {
			return ip.String()
		}
	}
	addresses, _ := net.InterfaceAddrs()
	for _, address := range addresses {
		if network, ok := address.(*net.IPNet); ok && network.IP.To4() != nil && network.IP.IsPrivate() {
			return network.IP.String()
		}
	}
	return ""
}
