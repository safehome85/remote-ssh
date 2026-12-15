package sshd

import (
	"crypto/ed25519"
	"crypto/rand"
	"net"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

func TestSSHServerKeyAuthAndExec(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("keygen failed: %v", err)
	}
	sshPub, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatalf("ssh pubkey failed: %v", err)
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatalf("signer failed: %v", err)
	}

	srv, err := NewServer(string(ssh.MarshalAuthorizedKey(sshPub)), t.TempDir())
	if err != nil {
		t.Fatalf("NewServer failed: %v", err)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen failed: %v", err)
	}
	defer ln.Close()
	go func() {
		conn, err := ln.Accept()
		if err == nil {
			srv.HandleConn(conn)
		}
	}()

	c2, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatalf("dial failed: %v", err)
	}

	clientCfg := &ssh.ClientConfig{
		User:            "User",
		Auth:            []ssh.AuthMethod{ssh.PublicKeys(signer)},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
	}
	conn, chans, reqs, err := ssh.NewClientConn(c2, "test", clientCfg)
	if err != nil {
		t.Fatalf("client handshake failed: %v", err)
	}
	client := ssh.NewClient(conn, chans, reqs)
	defer client.Close()

	sess, err := client.NewSession()
	if err != nil {
		t.Fatalf("NewSession failed: %v", err)
	}
	defer sess.Close()

	out, err := sess.CombinedOutput("echo sshd-ok")
	if err != nil {
		t.Fatalf("CombinedOutput failed: %v (%s)", err, string(out))
	}
	if strings.TrimSpace(string(out)) != "sshd-ok" {
		t.Fatalf("got %q, want %q", strings.TrimSpace(string(out)), "sshd-ok")
	}
}
