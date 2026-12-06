package store

import (
	"database/sql"
	"errors"
)

type GiftCard struct {
	Card      string `json:"card"`
	CardType  int32  `json:"card_type"`
	CardPType int32  `json:"card_ptype"`
	Attribute int32  `json:"attribute"`
	ValidFrom int64  `json:"valid_from"`
	ValidTo   int64  `json:"valid_to"`
	MaxUses   int32  `json:"max_uses"`
	Used      int32  `json:"used"`
	Cluster   int32  `json:"cluster"` // 0 = any
	Note      string `json:"note"`
	CreatedAt int64  `json:"created_at"`
}

// Gift card result codes sent back in UseGiftCard_Re.retcode. Only 0 is known to mean success to ctrl;
// the others are this service's own and are not verified against the game yet.
const (
	GiftOK        = 0
	GiftNotFound  = 1
	GiftUsed      = 2
	GiftExpired   = 3
	GiftWrongSrv  = 4
	GiftDisabled  = 5
	GiftException = 6
)

func (s *Store) AddGiftCard(g GiftCard) error {
	if g.MaxUses <= 0 {
		g.MaxUses = 1
	}
	_, err := s.DB.Exec(`INSERT INTO giftcards (card, card_type, card_ptype, attribute, valid_from, valid_to, max_uses, cluster, note, created_at)
 VALUES (?,?,?,?,?,?,?,?,?,?)`, g.Card, g.CardType, g.CardPType, g.Attribute, g.ValidFrom, g.ValidTo, g.MaxUses, g.Cluster, g.Note, now())
	return err
}

func (s *Store) GiftCards(limit int) ([]GiftCard, error) {
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	rows, err := s.DB.Query(`SELECT card, card_type, card_ptype, attribute, valid_from, valid_to, max_uses, used, cluster, note, created_at
 FROM giftcards ORDER BY created_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []GiftCard
	for rows.Next() {
		var g GiftCard
		if err := rows.Scan(&g.Card, &g.CardType, &g.CardPType, &g.Attribute, &g.ValidFrom, &g.ValidTo, &g.MaxUses, &g.Used,
			&g.Cluster, &g.Note, &g.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

func (s *Store) DeleteGiftCard(card string) error {
	_, err := s.DB.Exec(`DELETE FROM giftcards WHERE card = ?`, card)
	return err
}

// UseGiftCard checks and records one use in a transaction.
func (s *Store) UseGiftCard(card, account string, roleID int64, cluster int32) (GiftCard, int32, error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return GiftCard{}, GiftException, err
	}
	defer tx.Rollback()
	var g GiftCard
	err = tx.QueryRow(`SELECT card, card_type, card_ptype, attribute, valid_from, valid_to, max_uses, used, cluster FROM giftcards WHERE card = ?`, card).
		Scan(&g.Card, &g.CardType, &g.CardPType, &g.Attribute, &g.ValidFrom, &g.ValidTo, &g.MaxUses, &g.Used, &g.Cluster)
	if errors.Is(err, sql.ErrNoRows) {
		return g, GiftNotFound, nil
	}
	if err != nil {
		return g, GiftException, err
	}
	t := now()
	if (g.ValidFrom != 0 && t < g.ValidFrom) || (g.ValidTo != 0 && t > g.ValidTo) {
		return g, GiftExpired, nil
	}
	if g.Cluster != 0 && g.Cluster != cluster {
		return g, GiftWrongSrv, nil
	}
	if g.Used >= g.MaxUses {
		return g, GiftUsed, nil
	}
	res, err := tx.Exec(`INSERT INTO giftcard_uses (card, account, role_id, cluster, at) VALUES (?,?,?,?,?) ON CONFLICT DO NOTHING`,
		card, account, roleID, cluster, t)
	if err != nil {
		return g, GiftException, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return g, GiftUsed, nil // this character already used it
	}
	if _, err := tx.Exec(`UPDATE giftcards SET used = used + 1 WHERE card = ?`, card); err != nil {
		return g, GiftException, err
	}
	return g, GiftOK, tx.Commit()
}
