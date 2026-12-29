package main

import (
	"fmt"
	"hash/fnv"
	"io"
	"net"
	"strings"
	"time"
)

// alone makes sure no other run uses the same work trees: a second one would
// check them out again under the first. The mark is a listener on this PC's
// loopback, which goes away with the process however it ends. A port that is
// taken or refused for another reason stops nothing.
func alone(root string) (done func(), err error) {
	h := fnv.New32a()
	_, _ = h.Write([]byte(strings.ToLower(root)))
	addr := fmt.Sprintf("127.0.0.1:%d", 21000+h.Sum32()%20000)
	name := "agento-regress " + strings.ToLower(root)
	l, err := net.Listen("tcp", addr)
	if err != nil {
		c, err := net.DialTimeout("tcp", addr, 2*time.Second)
		if err != nil {
			return func() {}, nil
		}
		defer c.Close()
		_ = c.SetDeadline(time.Now().Add(2 * time.Second))
		if said, _ := io.ReadAll(io.LimitReader(c, 4096)); string(said) == name {
			return nil, fmt.Errorf("another run of this script is using %s; wait until it ends", root)
		}
		return func() {}, nil
	}
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			_, _ = io.WriteString(c, name)
			_ = c.Close()
		}
	}()
	return func() { _ = l.Close() }, nil
}
