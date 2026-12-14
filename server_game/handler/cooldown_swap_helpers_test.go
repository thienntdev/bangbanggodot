package handler

import (
	"sync"
	"testing"

	"bangbang-server/protocol"
)

type captureSender struct {
	mu     sync.Mutex
	frames [][]byte
}

func (s *captureSender) Send(frame []byte) error {
	cp := append([]byte(nil), frame...)
	s.mu.Lock()
	s.frames = append(s.frames, cp)
	s.mu.Unlock()
	return nil
}

func (s *captureSender) Close() {}

func (s *captureSender) drain() [][]byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.frames
	s.frames = nil
	return out
}

type decodedWireSwap struct {
	SkillID      uint32
	SlotNo       uint8
	Count        int8
	EndTimeMS    uint64
	NextChargeMS uint64
}

type decodedWireCD struct {
	SkillID      uint32
	SlotNo       uint8
	Count        int8
	EndTimeMS    uint64
	NextChargeMS uint64
	OwnerID      uint32
}

func readWireU64(r *protocol.Reader) (uint64, error) {
	lo, hi, err := r.GetU64Words()
	if err != nil {
		return 0, err
	}
	return uint64(lo) | (uint64(hi) << 32), nil
}

func collectWireSwapAndCD(t *testing.T, frames [][]byte) ([]decodedWireSwap, []decodedWireCD) {
	t.Helper()
	var swaps []decodedWireSwap
	var cds []decodedWireCD
	for _, f := range frames {
		msgID, _, body, err := protocol.ParseFrameHeader(f)
		if err != nil {
			continue
		}
		switch msgID {
		case protocol.MsgNotifySwapSkill:
			r := protocol.NewReader(body)
			skillID, _ := r.GetU32()
			slotNo, _ := r.GetU8()
			cnt, _ := r.GetI8()
			endMS, _ := readWireU64(r)
			nextMS, _ := readWireU64(r)
			swaps = append(swaps, decodedWireSwap{SkillID: skillID, SlotNo: slotNo, Count: cnt, EndTimeMS: endMS, NextChargeMS: nextMS})
		case protocol.MsgNotifySkillCoolTime:
			r := protocol.NewReader(body)
			skillID, _ := r.GetU32()
			slotNo, _ := r.GetU8()
			cnt, _ := r.GetI8()
			endMS, _ := readWireU64(r)
			nextMS, _ := readWireU64(r)
			ownerID, _ := r.GetU32()
			cds = append(cds, decodedWireCD{SkillID: skillID, SlotNo: slotNo, Count: cnt, EndTimeMS: endMS, NextChargeMS: nextMS, OwnerID: ownerID})
		}
	}
	return swaps, cds
}

func collectSceneBlownAndExpired(t *testing.T, frames [][]byte) (blown []uint32, expired []uint32) {
	t.Helper()
	for _, f := range frames {
		msgID, _, body, err := protocol.ParseFrameHeader(f)
		if err != nil || msgID != protocol.MsgSyncSceneData {
			continue
		}
		r := protocol.NewReader(body)
		c1, _ := r.GetU16()
		c2, _ := r.GetU16()
		c3, _ := r.GetU16()
		if c1 != 0 || c2 != 0 || c3 != 0 {
			continue
		}
		hpCnt, _ := r.GetU16()
		for i := uint16(0); i < hpCnt; i++ {
			_, _ = r.GetU32()
			_, _ = r.GetI32()
		}
		deadCnt, _ := r.GetU16()
		for i := uint16(0); i < deadCnt; i++ {
			_, _ = r.GetU32()
			_, _ = r.GetI16()
			_, _ = r.GetI16()
		}
		mpCnt, _ := r.GetU16()
		if mpCnt != 0 {
			continue
		}
		blowCnt, _ := r.GetU16()
		for i := uint16(0); i < blowCnt; i++ {
			if id, e := r.GetU32(); e == nil {
				blown = append(blown, id)
			}
		}
		delCnt, _ := r.GetU16()
		if delCnt != 0 {
			continue
		}
		overCnt, _ := r.GetU16()
		for i := uint16(0); i < overCnt; i++ {
			if id, e := r.GetU32(); e == nil {
				expired = append(expired, id)
			}
		}
	}
	return blown, expired
}
