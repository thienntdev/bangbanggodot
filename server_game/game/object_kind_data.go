package game

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"sync"
)

var (
	objectKindMu      sync.RWMutex
	sceneItemTplSet   = make(map[uint32]bool)
	ainpcTplSet       = make(map[uint32]bool)
	objectKindInitDef = sync.Once{}
)

// knownFallbackAINpcTemplates covers summon/clone/turret templates when static JSON isn't loaded (e.g. unit tests).
var knownFallbackAINpcTemplates = map[uint32]bool{
	20001: true, 20002: true, 20003: true, 20004: true, 20005: true,
	20006: true, 20007: true, 20008: true, 20009: true, 20010: true,
	20011: true, 20012: true, 20013: true, 20014: true, 20015: true,
	20016: true, 20017: true, 20018: true, 20019: true, 20020: true,
	370402: true, 451401: true, 373201: true, 373202: true, 615201: true, 615202: true,
	368402: true, 608402: true,
	389401: true,
	357201: true, 487201: true, 488201: true,
	325511: true,
}

// LoadObjectKindCatalog loads SceneItem (e/index.json["items"]) and AINpc (l/ainpc.json["t"]) template sets.
func LoadObjectKindCatalog(staticDir string) {
	if staticDir == "" {
		return
	}
	itemsMap := make(map[uint32]bool)
	ainpcMap := make(map[uint32]bool)

	if data, err := os.ReadFile(filepath.Join(staticDir, "godot", "a", "e", "index.json")); err == nil {
		var raw struct {
			Items map[string]json.RawMessage `json:"items"`
		}
		if json.Unmarshal(data, &raw) == nil {
			for k := range raw.Items {
				if id, err := strconv.ParseUint(k, 10, 32); err == nil && id > 0 {
					itemsMap[uint32(id)] = true
				}
			}
		}
	}

	if data, err := os.ReadFile(filepath.Join(staticDir, "godot", "a", "l", "ainpc.json")); err == nil {
		var raw struct {
			T map[string]json.RawMessage `json:"t"`
		}
		if json.Unmarshal(data, &raw) == nil {
			for k := range raw.T {
				if id, err := strconv.ParseUint(k, 10, 32); err == nil && id > 0 {
					ainpcMap[uint32(id)] = true
				}
			}
		}
	}

	objectKindMu.Lock()
	if len(itemsMap) > 0 {
		sceneItemTplSet = itemsMap
	}
	if len(ainpcMap) > 0 {
		ainpcTplSet = ainpcMap
	}
	objectKindMu.Unlock()
}

// ResolveObjectKind picks 4 (SceneItem -> _draw_item) or 5 (AINpc -> _draw_ainpc) for Msg 1556 object IDs.
func ResolveObjectKind(visTemplate uint32, explicitKind uint8, destroyOnExpire bool) uint8 {
	if explicitKind == 4 || explicitKind == 5 {
		return explicitKind
	}
	if knownFallbackAINpcTemplates[visTemplate] {
		return 5
	}
	objectKindMu.RLock()
	isItem := sceneItemTplSet[visTemplate]
	isAINpc := ainpcTplSet[visTemplate]
	objectKindMu.RUnlock()

	if isAINpc && !isItem {
		return 5
	}
	if isItem {
		return 4
	}
	if destroyOnExpire {
		return 4
	}
	return 5
}
