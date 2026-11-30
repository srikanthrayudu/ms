package grpcclient

import "testing"

func TestDial(t *testing.T) {
	conn, err := Dial("passthrough:///localhost:50051")
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	if conn == nil {
		t.Fatal("expected non-nil ClientConn")
	}
	if err := conn.Close(); err != nil {
		t.Errorf("Close: %v", err)
	}
}
