package main

import (
	"database/sql"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"time"

	"bangbang-server/game"
	_ "github.com/lib/pq"
)

const defaultDatabaseURL = "postgresql://bangbang_wy6y_user:0ANTGQ2sbtBOMn5e0HGcwjRhWyfxXp4I@dpg-dc43nrt9el5s73a4tl70-a.singapore-postgres.render.com/bangbang_wy6y"

func main() {
	level := flag.Int("level", 1, "minimum tank level to set for unlocked/existing tanks")
	flag.Parse()
	username := "hello"
	if flag.NArg() > 0 && flag.Arg(0) != "" {
		username = flag.Arg(0)
	}
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		dbURL = defaultDatabaseURL
	}
	staticDir, _ := filepath.Abs("../server/public")
	game.LoadTankUpgradeXML(staticDir)

	db, err := sql.Open("postgres", dbURL+"?sslmode=require")
	if err != nil {
		log.Fatalf("open db: %v", err)
	}
	defer db.Close()

	var charID int64
	var charName string
	err = db.QueryRow(`
		SELECT c.char_id, c.name
		FROM characters c
		JOIN users u ON u.user_id = c.user_id
		WHERE LOWER(u.username) = LOWER($1) OR LOWER(c.name) = LOWER($1)
		ORDER BY c.char_id ASC
		LIMIT 1`, username).Scan(&charID, &charName)
	if err != nil {
		if r, qerr := db.Query(`SELECT u.username, c.char_id, c.name FROM characters c JOIN users u ON u.user_id = c.user_id ORDER BY c.char_id ASC LIMIT 10`); qerr == nil {
			defer r.Close()
			fmt.Println("Available characters:")
			for r.Next() {
				var un, cn string
				var cid int64
				if r.Scan(&un, &cid, &cn) == nil {
					fmt.Printf("  username=%q char_id=%d name=%q\n", un, cid, cn)
				}
			}
		}
		log.Fatalf("find user %q: %v", username, err)
	}
	fmt.Printf("Found user=%s char_id=%d name=%s\n", username, charID, charName)

	// 1. Unlock all tanks
	ownedTanks := make(map[uint32]bool)
	rows, err := db.Query(`SELECT tank_id FROM character_tanks WHERE char_id = $1`, charID)
	if err != nil {
		log.Fatalf("query tanks: %v", err)
	}
	for rows.Next() {
		var tid uint32
		if rows.Scan(&tid) == nil {
			ownedTanks[tid] = true
		}
	}
	rows.Close()

	tankIDs := game.AllTankUpIDs()
	sort.Slice(tankIDs, func(i, j int) bool { return tankIDs[i] < tankIDs[j] })
	now := time.Now().Unix()
	addedTanks := 0
	for _, tid := range tankIDs {
		if ownedTanks[tid] {
			continue
		}
		uuid := fmt.Sprintf("unlock-%d-%d", charID, tid)
		_, err := db.Exec(`
			INSERT INTO character_tanks (tank_uuid, char_id, tank_id, tank_level, ext_flag, cont_type, exist_time)
			VALUES ($1, $2, $3, $4, 0, 0, 0)
			ON CONFLICT (tank_uuid) DO NOTHING`, uuid, charID, tid, *level)
		if err != nil {
			log.Printf("insert tank %d error: %v", tid, err)
			continue
		}
		addedTanks++
	}

	// 2. Unlock all skins (cont_type = 6)
	ownedSkins := make(map[uint32]bool)
	var maxSlot int16 = -1
	srows, err := db.Query(`SELECT template_id, slot_no FROM character_items WHERE char_id = $1 AND cont_type = 6`, charID)
	if err != nil {
		log.Fatalf("query skins: %v", err)
	}
	for srows.Next() {
		var tpl uint32
		var slot int16
		if srows.Scan(&tpl, &slot) == nil {
			ownedSkins[tpl] = true
			if slot > maxSlot {
				maxSlot = slot
			}
		}
	}
	srows.Close()

	skinIDs := game.AllSkinItemIDs()
	sort.Slice(skinIDs, func(i, j int) bool { return skinIDs[i] < skinIDs[j] })
	addedSkins := 0
	nextSlot := maxSlot + 1
	for _, sid := range skinIDs {
		if ownedSkins[sid] {
			continue
		}
		uuid := fmt.Sprintf("skin-%d-%d", charID, sid)
		_, err := db.Exec(`
			INSERT INTO character_items (item_uuid, char_id, cont_type, slot_no, template_id, count, level, create_time)
			VALUES ($1, $2, 6, $3, $4, 1, 1, $5)
			ON CONFLICT DO NOTHING`, uuid, charID, nextSlot, sid, now)
		if err != nil {
			log.Printf("insert skin %d error: %v", sid, err)
			continue
		}
		nextSlot++
		addedSkins++
	}

	updatedLevels := int64(0)
	if *level > 1 {
		res, err := db.Exec(`UPDATE character_tanks SET tank_level = $1 WHERE char_id = $2 AND tank_level < $1`, *level, charID)
		if err != nil {
			log.Printf("update tank levels error: %v", err)
		} else if n, rerr := res.RowsAffected(); rerr == nil {
			updatedLevels = n
		}
	}

	fmt.Printf("Done! Added %d tanks (total %d), updated %d tanks to >= level %d, and added %d skins (total %d) for %s.\n",
		addedTanks, len(ownedTanks)+addedTanks, updatedLevels, *level, addedSkins, len(ownedSkins)+addedSkins, username)
}
