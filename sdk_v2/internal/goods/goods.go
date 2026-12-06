// Package goods loads Charge.xml, the list of packs billing can grant.
package goods

import (
	"encoding/xml"
	"fmt"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
)

type Item struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Desc        string  `json:"desc"`
	Price       float64 `json:"price"`
	Cents       int32   `json:"cents"`
	Cash        int32   `json:"cash"`         // cashAdd: topazes credited
	Type        int32   `json:"type"`         // itemType: 0 = activity pack, 1 = cash
	SubType     int32   `json:"sub_type"`     // itemSubType
	LeafType    int32   `json:"leaf_type"`    // itemLeafType
	ActivityID  int32   `json:"activity_id"`  // informational (the old billing ignored it)
	Currency    string  `json:"currency"`     // itemCurrency
	ChannelID   int32   `json:"channel_id"`   // optional channelID attribute
}

// ActivityTID / ActivityIdx are what AddCash carries, exactly as the old billing set them:
// activity packs (type 0) send sub type / leaf type, cash packs send 0 / 0.
func (it Item) ActivityTID() int32 {
	if it.Type == 0 {
		return it.SubType
	}
	return 0
}

func (it Item) ActivityIdx() int32 {
	if it.Type == 0 {
		return it.LeafType
	}
	return 0
}

type Catalog struct {
	mu    sync.RWMutex
	items map[string]Item
	path  string
}

func NewCatalog(path string) *Catalog { return &Catalog{path: path, items: map[string]Item{}} }

func (c *Catalog) Get(id string) (Item, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	it, ok := c.items[id]
	return it, ok
}

func (c *Catalog) List() []Item {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make([]Item, 0, len(c.items))
	for _, it := range c.items {
		out = append(out, it)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// Reload parses the file and swaps the catalog only when the whole file is valid.
// The old billing aborted the process on a bad row; here a bad file is refused and the previous list stays.
func (c *Catalog) Reload() (int, []string, error) {
	items, warns, err := Parse(c.path)
	if err != nil {
		return 0, warns, err
	}
	c.mu.Lock()
	c.items = items
	c.mu.Unlock()
	return len(items), warns, nil
}

type xmlItem struct {
	Attrs []xml.Attr `xml:",any,attr"`
}

type xmlRoot struct {
	Items []xmlItem `xml:"item"`
}

func Parse(path string) (map[string]Item, []string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	var root xmlRoot
	if err := xml.Unmarshal(b, &root); err != nil {
		return nil, nil, fmt.Errorf("%s: %w", path, err)
	}
	items := map[string]Item{}
	var warns []string
	for i, x := range root.Items {
		a := map[string]string{}
		for _, at := range x.Attrs {
			a[at.Name.Local] = strings.TrimSpace(at.Value)
		}
		row := fmt.Sprintf("item #%d (%s)", i+1, a["itemID"])
		it := Item{ID: a["itemID"], Name: a["itemName"], Desc: a["itemDes"], Currency: a["itemCurrency"]}
		if it.ID == "" {
			return nil, warns, fmt.Errorf("%s: empty itemID", row)
		}
		if _, dup := items[it.ID]; dup {
			return nil, warns, fmt.Errorf("%s: duplicate itemID", row)
		}
		var perr error
		num := func(k string, req bool) int32 {
			s, ok := a[k]
			if !ok || s == "" {
				if req && perr == nil {
					perr = fmt.Errorf("%s: missing %s", row, k)
				}
				return 0
			}
			v, err := strconv.Atoi(s)
			if err != nil && perr == nil {
				perr = fmt.Errorf("%s: %s=%q is not a number", row, k, s)
			}
			return int32(v)
		}
		it.Price, err = strconv.ParseFloat(a["itemPrice"], 64)
		if err != nil || it.Price <= 0 {
			return nil, warns, fmt.Errorf("%s: bad itemPrice %q", row, a["itemPrice"])
		}
		it.Cents = int32(math.Round(it.Price * 100))
		it.Cash = num("cashAdd", true)
		it.Type = num("itemType", true)
		it.SubType = num("itemSubType", true)
		it.LeafType = num("itemLeafType", true)
		it.ActivityID = num("activityID", false)
		it.ChannelID = num("channelID", false)
		if perr != nil {
			return nil, warns, perr
		}
		if it.Type != 0 && it.Type != 1 {
			return nil, warns, fmt.Errorf("%s: itemType must be 0 or 1", row)
		}
		if it.SubType < 0 || it.LeafType < 0 || it.Cash < 0 {
			return nil, warns, fmt.Errorf("%s: negative cashAdd / itemSubType / itemLeafType", row)
		}
		if it.Type == 1 && it.Cash == 0 {
			warns = append(warns, row+": cash pack with cashAdd=0")
		}
		items[it.ID] = it
	}
	if len(items) == 0 {
		return nil, warns, fmt.Errorf("%s: no <item> rows", path)
	}
	return items, warns, nil
}
