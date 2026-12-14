package protocol

import (
	"encoding/binary"
	"reflect"
	"testing"
)

func decodeNotifySelfSkills(t *testing.T, info *TankBattleInfo) map[uint8]uint32 {
	t.Helper()
	frame := EncodeNotifySelfData(info)
	if len(frame) < FrameHeaderSize {
		t.Fatalf("frame too short: %d", len(frame))
	}
	if msgID := int16(binary.LittleEndian.Uint16(frame[2:4])); msgID != MsgNotifySelfData {
		t.Fatalf("expected msgID %d, got %d", MsgNotifySelfData, msgID)
	}
	r := NewReader(frame[FrameHeaderSize:])
	// putTankInfo header: ObjID(u32), AcctOid(u32), X(i16), Y(i16), HP(i32), MaxHP(i32), Star(u8), Camp(u8), Name(utf8)
	if _, err := r.GetU32(); err != nil {
		t.Fatal(err)
	}
	if _, err := r.GetU32(); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if _, err := r.GetI16(); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 2; i++ {
		if _, err := r.GetI32(); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 2; i++ {
		if _, err := r.GetU8(); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := r.GetUTF8(); err != nil {
		t.Fatal(err)
	}
	// m_buffVec count (0), LifeCount(i16), BattleExp(u32), BattleLevel(u8), TankLevel(u8), MP(i32), MaxMP(i32), Shield(i32)
	buffCnt, err := r.GetU16()
	if err != nil || buffCnt != 0 {
		t.Fatalf("unexpected m_buffVec count=%d err=%v", buffCnt, err)
	}
	if _, err := r.GetI16(); err != nil {
		t.Fatal(err)
	}
	if _, err := r.GetU32(); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if _, err := r.GetU8(); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 3; i++ {
		if _, err := r.GetI32(); err != nil {
			t.Fatal(err)
		}
	}
	// FireRate(i16), MoveSpeed(i16), m_skillVec count(u16)
	for i := 0; i < 2; i++ {
		if _, err := r.GetI16(); err != nil {
			t.Fatal(err)
		}
	}
	skillCnt, err := r.GetU16()
	if err != nil {
		t.Fatal(err)
	}
	got := make(map[uint8]uint32, skillCnt)
	for i := uint16(0); i < skillCnt; i++ {
		propsID, err := r.GetU32()
		if err != nil {
			t.Fatal(err)
		}
		slotNo, err := r.GetU8()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := r.GetI8(); err != nil {
			t.Fatal(err)
		}
		for w := 0; w < 2; w++ {
			if _, _, err := r.GetU64Words(); err != nil {
				t.Fatal(err)
			}
		}
		got[slotNo] = propsID
	}
	// trailing itemCnt(u16) + 3*u8 (kills/deaths/assists)
	if _, err := r.GetU16(); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		if _, err := r.GetU8(); err != nil {
			t.Fatal(err)
		}
	}
	if r.Remaining() != 0 {
		t.Fatalf("expected 0 remaining bytes, got %d", r.Remaining())
	}
	return got
}

func TestEncodeNotifySelfDataSkillSlots(t *testing.T) {
	tests := []struct {
		name string
		info *TankBattleInfo
		want map[uint8]uint32
	}{
		{
			name: "Sponge passive slot 3 without R",
			info: &TankBattleInfo{
				ObjID:        101,
				AcctOid:      101,
				Name:         "Sponge",
				NormalBullet: 319100,
				Skills:       [4]uint32{319201, 319301, 319101, 0},
			},
			want: map[uint8]uint32{
				0: 319100,
				1: 319201,
				2: 319301,
				3: 319101,
			},
		},
		{
			name: "Luffy passive slot 3 without R",
			info: &TankBattleInfo{
				ObjID:        104,
				AcctOid:      104,
				Name:         "Luffy",
				NormalBullet: 320100,
				Skills:       [4]uint32{320301, 320201, 320101, 0},
			},
			want: map[uint8]uint32{
				0: 320100,
				1: 320301,
				2: 320201,
				3: 320101,
			},
		},
		{
			name: "Tank with both passive slot 3 and R slot 10",
			info: &TankBattleInfo{
				ObjID:        102,
				AcctOid:      102,
				Name:         "ThanhGiong",
				NormalBullet: 317100,
				Skills:       [4]uint32{317201, 317301, 317101, 317401},
			},
			want: map[uint8]uint32{
				0:  317100,
				1:  317201,
				2:  317301,
				3:  317101,
				10: 317401,
			},
		},
		{
			name: "Kurumi skips virtual passive 370101",
			info: &TankBattleInfo{
				ObjID:        103,
				AcctOid:      103,
				Name:         "Kurumi",
				NormalBullet: 370001,
				Skills:       [4]uint32{370201, 370301, 370101, 370401},
			},
			want: map[uint8]uint32{
				0:  370001,
				1:  370201,
				2:  370301,
				10: 370401,
			},
		},
		{
			name: "Songoku rework active R slot 10 without passive slot 3",
			info: &TankBattleInfo{
				ObjID:        105,
				AcctOid:      105,
				Name:         "Songoku",
				NormalBullet: 316100,
				Skills:       [4]uint32{316201, 316301, 0, 316101},
			},
			want: map[uint8]uint32{
				0:  316100,
				1:  316201,
				2:  316301,
				10: 316101,
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := decodeNotifySelfSkills(t, tc.info)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("skill slots mismatch:\ngot:  %v\nwant: %v", got, tc.want)
			}
		})
	}
}
