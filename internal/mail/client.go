// Package mail implements iCloud Mail access over IMAP.
package mail

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/emersion/go-imap/v2/imapclient"
)

const (
	defaultIMAPAddress      = "imap.mail.me.com:993"
	defaultDialTimeout      = 30 * time.Second
	defaultOperationTimeout = 60 * time.Second
)

// Client is a lazy, serialized IMAP client for one iCloud account.
type Client struct {
	mu               sync.Mutex
	email            string
	password         string
	address          string
	dialTimeout      time.Duration
	operationTimeout time.Duration
	client           *imapclient.Client
}

// New creates a lazy iCloud IMAP client without opening a network connection.
func New(email, password string) *Client {
	return &Client{
		email:            email,
		password:         password,
		address:          defaultIMAPAddress,
		dialTimeout:      defaultDialTimeout,
		operationTimeout: defaultOperationTimeout,
	}
}

// Close immediately closes the IMAP connection if one has been opened.
func (c *Client) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.closeLocked()
}

// Account returns the configured account email address.
func (c *Client) Account() string {
	return c.email
}

func (c *Client) withClient(ctx context.Context, fn func(*imapclient.Client) error) error {
	ctx, cancel := c.operationContext(ctx)
	defer cancel()

	if err := ctx.Err(); err != nil {
		return err
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	if err := c.ensureConnectedLocked(ctx); err != nil {
		return err
	}

	client := c.client
	return c.runLocked(ctx, client, fn)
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

	conn, err := c.dialTLS(ctx)
	if err != nil {
		return fmt.Errorf("imap connect: %w", err)
	}

	client := imapclient.New(conn, nil)
	if err := c.waitCommand(ctx, client, client.Login(c.email, c.password)); err != nil {
		closeClientAsync(client)
		return fmt.Errorf("imap login: %w", err)
	}

	c.client = client
	return nil
}

func (c *Client) dialTLS(ctx context.Context) (net.Conn, error) {
	dialer := &net.Dialer{Timeout: c.dialTimeout}
	raw, err := dialer.DialContext(ctx, "tcp", c.address)
	if err != nil {
		return nil, err
	}

	host, _, err := net.SplitHostPort(c.address)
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

func (c *Client) waitCommand(ctx context.Context, client *imapclient.Client, cmd *imapclient.Command) error {
	done := make(chan error, 1)
	go func() {
		done <- cmd.Wait()
	}()

	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		closeClientAsync(client)
		return ctx.Err()
	}
}

func (c *Client) runLocked(ctx context.Context, client *imapclient.Client, fn func(*imapclient.Client) error) error {
	done := make(chan error, 1)
	go func() {
		done <- fn(client)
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

func (c *Client) closeLocked() error {
	return c.closeClientLocked(c.client)
}

func (c *Client) detachClientLocked(client *imapclient.Client) {
	if client != nil && c.client == client {
		c.client = nil
	}
}

func (c *Client) closeClientLocked(client *imapclient.Client) error {
	if client == nil {
		return nil
	}
	c.detachClientLocked(client)
	return client.Close()
}

func closeClientAsync(client *imapclient.Client) {
	if client == nil {
		return
	}
	go func() {
		_ = client.Close()
	}()
}
