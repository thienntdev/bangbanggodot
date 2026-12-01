package protocol

import (
	"encoding/binary"
	"testing"
)

func TestEncodeNotifyKillInfoWithAssists(t *testing.T) {
	assists := []uint32{102, 105}
	frame := EncodeNotifyKillInfo(101, 201, 349401, 450, -120, 2, 3, 4, true, assists)
	if len(frame) < FrameHeaderSize {
		t.Fatalf("frame too short: %d", len(frame))
	}
	msgID := int16(binary.LittleEndian.Uint16(frame[2:4]))
	if msgID != MsgNotifyKillInfo {
		t.Fatalf("expected msgID %d, got %d", MsgNotifyKillInfo, msgID)
	}
	body := frame[FrameHeaderSize:]
	// 3*u32 (12) + 2*i16 (4) + 4*u8 (4) + u16 count (2) + 2*u32 assists (8) = 30 bytes
	if len(body) != 30 {
		t.Fatalf("expected 30 body bytes, got %d", len(body))
	}
	if got := binary.LittleEndian.Uint16(body[20:22]); got != 2 {
		t.Fatalf("expected assist_count=2, got %d", got)
	}
	if got := binary.LittleEndian.Uint32(body[22:26]); got != 102 {
		t.Fatalf("expected first assist=102, got %d", got)
	}
	if got := binary.LittleEndian.Uint32(body[26:30]); got != 105 {
		t.Fatalf("expected second assist=105, got %d", got)
	}
}
