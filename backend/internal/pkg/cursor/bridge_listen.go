package cursor

import "net"

func listenTCP(network, address string) (netListenerCloser, error) {
	return net.Listen(network, address)
}

type netListenerCloser interface {
	net.Listener
}
