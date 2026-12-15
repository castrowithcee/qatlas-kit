//go:build !linux && !darwin && !windows

package localipc

import (
	"context"
	"net"
)

func servicePath(ServiceEndpoint) (string, error) { return "", ErrUnsupported }

func listenService(ServiceEndpoint, ListenOptions) (net.Listener, error) { return nil, ErrUnsupported }

func dialService(context.Context, ServiceEndpoint) (net.Conn, error) { return nil, ErrUnsupported }

func checkServiceEndpointDir(ServiceEndpoint) error { return ErrUnsupported }

func peerOf(net.Conn) (Peer, error) { return Peer{}, ErrUnsupported }
