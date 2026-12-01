package agent

import (
	"fmt"
	"strings"
)

type capped struct {
	headMax, tailMax int
	head, tail       []byte
	total            int
}

func newCapped(headMax, tailMax int) *capped {
	return &capped{headMax: headMax, tailMax: tailMax}
}

func (c *capped) Write(p []byte) (int, error) {
	n := len(p)
	c.total += n
	if room := c.headMax - len(c.head); room > 0 {
		take := min(room, len(p))
		c.head = append(c.head, p[:take]...)
		p = p[take:]
	}
	if len(p) > 0 {
		c.tail = append(c.tail, p...)
		if over := len(c.tail) - c.tailMax; over > 0 {
			c.tail = append(c.tail[:0], c.tail[over:]...)
		}
	}
	return n, nil
}

func (c *capped) truncated() bool {
	return c.total > len(c.head)+len(c.tail)
}

func (c *capped) String() string {
	head := strings.ToValidUTF8(string(c.head), "�")
	if !c.truncated() {
		return strings.ToValidUTF8(string(c.head)+string(c.tail), "�")
	}
	cut := c.total - len(c.head) - len(c.tail)
	return head + fmt.Sprintf("\n… [truncated: %d of %d bytes cut] …\n", cut, c.total) + strings.ToValidUTF8(string(c.tail), "�")
}
