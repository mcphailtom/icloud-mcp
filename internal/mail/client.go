// Package mail implements iCloud Mail access over IMAP.
package mail

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"time"

	"github.com/emersion/go-imap/v2/imapclient"
)

const (
	defaultIMAPAddress      = "imap.mail.me.com:993"
	defaultDialTimeout      = 30 * time.Second
	defaultOperationTimeout = 60 * time.Second
)

// Client serializes IMAP operations for one account. Construct it with New.
type Client struct {
	slot             chan struct{}
	email            string
	password         string
	dial             func(context.Context) (net.Conn, error)
	operationTimeout time.Duration
	client           *imapclient.Client
}

// New creates a lazy iCloud IMAP client without opening a network connection.
func New(email, password string) *Client {
	return newClient(email, password, dialTLS)
}

func newClient(email, password string, dial func(context.Context) (net.Conn, error)) *Client {
	return &Client{
		slot:             make(chan struct{}, 1),
		email:            email,
		password:         password,
		dial:             dial,
		operationTimeout: defaultOperationTimeout,
	}
}

// Close waits for the current operation and closes the retained connection synchronously.
func (c *Client) Close() error {
	c.slot <- struct{}{}
	defer func() { <-c.slot }()

	client := c.client
	if client == nil {
		return nil
	}
	c.detachClientLocked(client)
	return client.Close()
}

// withClient serializes use of a captured connection, though fn may outlive the request.
func (c *Client) withClient(ctx context.Context, fn func(*imapclient.Client) error) error {
	ctx, cancel := c.operationContext(ctx)
	defer cancel()

	select {
	case c.slot <- struct{}{}:
		defer func() { <-c.slot }()
	case <-ctx.Done():
		return ctx.Err()
	}
	// Cancellation and the slot can become ready together.
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := c.ensureConnectedLocked(ctx); err != nil {
		return err
	}

	client := c.client
	return c.runWithTimeout(ctx, client, func() error {
		return fn(client)
	})
}

func (c *Client) operationContext(ctx context.Context) (context.Context, context.CancelFunc) {
	if c.operationTimeout <= 0 {
		return context.WithCancel(ctx)
	}
	return context.WithTimeout(ctx, c.operationTimeout)
}

func (c *Client) ensureConnectedLocked(ctx context.Context) error {
	if c.client != nil {
		select {
		case <-c.client.Closed():
			c.client = nil
		default:
			return nil
		}
	}

	conn, err := c.dial(ctx)
	if err != nil {
		return fmt.Errorf("imap connect: %w", err)
	}

	client := imapclient.New(conn, nil)
	if err := c.runWithTimeout(ctx, client, client.Login(c.email, c.password).Wait); err != nil {
		closeClientAsync(client)
		return fmt.Errorf("imap login: %w", err)
	}

	c.client = client
	return nil
}

func dialTLS(ctx context.Context) (net.Conn, error) {
	dialer := &net.Dialer{Timeout: defaultDialTimeout}
	raw, err := dialer.DialContext(ctx, "tcp", defaultIMAPAddress)
	if err != nil {
		return nil, err
	}

	host, _, err := net.SplitHostPort(defaultIMAPAddress)
	if err != nil {
		_ = raw.Close()
		return nil, err
	}

	conn := tls.Client(raw, &tls.Config{ServerName: host, NextProtos: []string{"imap"}})
	if err := conn.HandshakeContext(ctx); err != nil {
		_ = conn.Close()
		return nil, err
	}

	return conn, nil
}

// The caller holds the slot, but cancellation can return before fn finishes.
func (c *Client) runWithTimeout(ctx context.Context, client *imapclient.Client, fn func() error) error {
	done := make(chan error, 1)
	go func() {
		done <- fn()
	}()

	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		c.detachClientLocked(client)
		closeClientAsync(client)
		return ctx.Err()
	}
}

// Only the slot holder can detach the matching retained connection.
func (c *Client) detachClientLocked(client *imapclient.Client) {
	if client != nil && c.client == client {
		c.client = nil
	}
}

func closeClientAsync(client *imapclient.Client) {
	if client == nil {
		return
	}
	go func() {
		_ = client.Close()
	}()
}
