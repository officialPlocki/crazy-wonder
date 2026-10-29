package protocol

import (
	"testing"
	"time"
)

func TestFrameMarshalUnmarshal(t *testing.T) {
	// Create a test frame
	payload := []byte("test payload data")
	frame := NewDataFrame(12345, 1, 100, payload)

	// Marshal
	data, err := frame.MarshalBinary()
	if err != nil {
		t.Fatalf("MarshalBinary failed: %v", err)
	}

	// Unmarshal
	var decoded Frame
	err = decoded.UnmarshalBinary(data)
	if err != nil {
		t.Fatalf("UnmarshalBinary failed: %v", err)
	}

	// Verify fields
	if decoded.Magic != MagicNumber {
		t.Errorf("Magic mismatch: got %x, want %x", decoded.Magic, MagicNumber)
	}
	if decoded.Version != Version {
		t.Errorf("Version mismatch: got %d, want %d", decoded.Version, Version)
	}
	if decoded.SessionID != 12345 {
		t.Errorf("SessionID mismatch: got %d, want %d", decoded.SessionID, 12345)
	}
	if decoded.LinkID != 1 {
		t.Errorf("LinkID mismatch: got %d, want %d", decoded.LinkID, 1)
	}
	if decoded.SequenceNumber != 100 {
		t.Errorf("SequenceNumber mismatch: got %d, want %d", decoded.SequenceNumber, 100)
	}
	if string(decoded.Payload) != string(payload) {
		t.Errorf("Payload mismatch: got %s, want %s", decoded.Payload, payload)
	}
}

func TestFrameFlags(t *testing.T) {
	// Test data frame
	dataFrame := NewDataFrame(1, 1, 1, nil)
	if !dataFrame.IsData() {
		t.Error("DataFrame should have IsData() == true")
	}
	if dataFrame.IsHeartbeat() {
		t.Error("DataFrame should have IsHeartbeat() == false")
	}

	// Test heartbeat frame
	hbFrame := NewHeartbeatFrame(1, 1, 1)
	if hbFrame.IsData() {
		t.Error("Heartbeat frame should have IsData() == false")
	}
	if !hbFrame.IsHeartbeat() {
		t.Error("Heartbeat frame should have IsHeartbeat() == true")
	}
}

func TestReorderBufferInOrder(t *testing.T) {
	rb := NewReorderBuffer(0, 100)

	// Insert frames in order
	for i := uint64(0); i < 10; i++ {
		frame := NewDataFrame(1, 1, i, []byte("data"))
		deliverable := rb.Insert(frame)

		if len(deliverable) != 1 {
			t.Errorf("Expected 1 deliverable frame for seq %d, got %d", i, len(deliverable))
		}
		if deliverable[0].SequenceNumber != i {
			t.Errorf("Expected seq %d, got %d", i, deliverable[0].SequenceNumber)
		}
	}
}

func TestReorderBufferOutOfOrder(t *testing.T) {
	rb := NewReorderBuffer(0, 100)

	// Insert frame 0
	frame0 := NewDataFrame(1, 1, 0, []byte("data0"))
	deliverable := rb.Insert(frame0)
	if len(deliverable) != 1 {
		t.Errorf("Expected 1 deliverable frame, got %d", len(deliverable))
	}

	// Insert frame 2 (out of order)
	frame2 := NewDataFrame(1, 1, 2, []byte("data2"))
	deliverable = rb.Insert(frame2)
	if len(deliverable) != 0 {
		t.Errorf("Expected 0 deliverable frames for out-of-order, got %d", len(deliverable))
	}

	// Buffer should have 1 frame
	if rb.Size() != 1 {
		t.Errorf("Expected buffer size 1, got %d", rb.Size())
	}

	// Insert frame 1 (missing frame)
	frame1 := NewDataFrame(1, 1, 1, []byte("data1"))
	deliverable = rb.Insert(frame1)
	if len(deliverable) != 2 {
		t.Errorf("Expected 2 deliverable frames after missing frame, got %d", len(deliverable))
	}

	// Check order
	if deliverable[0].SequenceNumber != 1 {
		t.Errorf("Expected first seq 1, got %d", deliverable[0].SequenceNumber)
	}
	if deliverable[1].SequenceNumber != 2 {
		t.Errorf("Expected second seq 2, got %d", deliverable[1].SequenceNumber)
	}

	// Buffer should be empty now
	if rb.Size() != 0 {
		t.Errorf("Expected buffer size 0, got %d", rb.Size())
	}
}

func TestReorderBufferDuplicates(t *testing.T) {
	rb := NewReorderBuffer(0, 100)

	// Insert frame 0
	frame0 := NewDataFrame(1, 1, 0, []byte("data0"))
	deliverable := rb.Insert(frame0)
	if len(deliverable) != 1 {
		t.Errorf("Expected 1 deliverable frame, got %d", len(deliverable))
	}

	// Insert frame 0 again (duplicate)
	frame0Dup := NewDataFrame(1, 1, 0, []byte("data0-dup"))
	deliverable = rb.Insert(frame0Dup)
	if len(deliverable) != 0 {
		t.Errorf("Expected 0 deliverable frames for duplicate, got %d", len(deliverable))
	}
}

func TestReorderBufferFlush(t *testing.T) {
	rb := NewReorderBuffer(0, 100)

	// Insert some out-of-order frames with old timestamps
	oldTime := time.Now().Add(-2 * time.Second)
	frame2 := NewDataFrame(1, 1, 2, []byte("data2"))
	frame2.Timestamp = oldTime.UnixMicro()

	frame3 := NewDataFrame(1, 1, 3, []byte("data3"))
	frame3.Timestamp = oldTime.UnixMicro()

	rb.Insert(frame2)
	rb.Insert(frame3)

	// Buffer should have 2 frames
	if rb.Size() != 2 {
		t.Errorf("Expected buffer size 2, got %d", rb.Size())
	}

	// Flush old frames
	flushed := rb.Flush(1 * time.Second)
	if len(flushed) != 2 {
		t.Errorf("Expected 2 flushed frames, got %d", len(flushed))
	}

	// Buffer should be empty
	if rb.Size() != 0 {
		t.Errorf("Expected buffer size 0 after flush, got %d", rb.Size())
	}
}

func TestFrameTooSmall(t *testing.T) {
	var frame Frame
	err := frame.UnmarshalBinary([]byte{0x01, 0x02})
	if err == nil {
		t.Error("Expected error for too-small frame")
	}
}

func TestFrameInvalidMagic(t *testing.T) {
	data := make([]byte, MinFrameSize)
	data[0] = 0xFF // Invalid magic
	data[1] = 0xFF

	var frame Frame
	err := frame.UnmarshalBinary(data)
	if err == nil {
		t.Error("Expected error for invalid magic number")
	}
}
