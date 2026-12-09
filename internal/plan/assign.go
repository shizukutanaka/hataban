package plan

import (
	"errors"
	"fmt"
	"sort"
)

// Generate builds the duty table for the plan's period.
//
// Every school day × every spot gets exactly one household, subject
// to three hard constraints: the household can serve that spot, the
// weekday is not one of its unavailable days, and it is not already
// on duty at another spot the same day. Among the households that
// satisfy the constraints, the one with the fewest duties so far is
// chosen, which keeps the totals as even as the constraints allow.
// Slots nobody can fill are returned as Unassigned with a reason —
// never silently skipped.
func Generate(p *Plan) ([]Assignment, []Unassigned, error) {
	if err := p.Validate(); err != nil {
		return nil, nil, err
	}
	if len(p.Households) == 0 {
		return nil, nil, errors.New("名簿に世帯が登録されていません")
	}
	if len(p.Spots) == 0 {
		return nil, nil, errors.New("地点が登録されていません")
	}
	days, err := SchoolDays(p.Settings)
	if err != nil {
		return nil, nil, err
	}
	if len(days) == 0 {
		return nil, nil, errors.New("期間内に対象日（平日・祝日と休業日を除く）がありません")
	}
	// Every day × spot becomes exactly one entry, so the table size
	// is known before generating. Refuse a table Load would reject
	// instead of building one that can never be read back.
	if entries := len(days) * len(p.Spots); entries > MaxDutyEntries {
		return nil, nil, fmt.Errorf("当番表のエントリは%d件までです（%d件入力されています）", MaxDutyEntries, entries)
	}

	counts := make([]int, len(p.Households))
	var assignments []Assignment
	var unassigned []Unassigned

	for _, day := range days {
		wd := day.Weekday()
		date := dateKey(day)

		// Order the day's spots by fewest eligible households first,
		// so the hardest slots are filled before easy ones take the
		// remaining households.
		type slot struct {
			spot     string
			capable  []int // households that can serve the spot at all
			eligible []int // capable and available on this weekday
		}
		slots := make([]slot, 0, len(p.Spots))
		for _, spot := range p.Spots {
			var s slot
			s.spot = spot
			for i, h := range p.Households {
				if !h.CanServe(spot) {
					continue
				}
				s.capable = append(s.capable, i)
				if h.AvailableOn(wd) {
					s.eligible = append(s.eligible, i)
				}
			}
			slots = append(slots, s)
		}
		sort.SliceStable(slots, func(i, j int) bool {
			return len(slots[i].eligible) < len(slots[j].eligible)
		})

		usedToday := map[int]bool{}
		// atSlot[si] is the household placed at slots[si] today (-1
		// while unfilled); slotOf[h] is the inverse. They let the
		// repair step walk reassignment chains when the greedy pick
		// paints itself into a corner.
		atSlot := make([]int, len(slots))
		slotOf := make([]int, len(p.Households))
		for i := range atSlot {
			atSlot[i] = -1
		}
		for i := range slotOf {
			slotOf[i] = -1
		}
		place := func(si, h int) {
			if prev := atSlot[si]; prev >= 0 {
				slotOf[prev] = -1
				delete(usedToday, prev)
			}
			if cur := slotOf[h]; cur >= 0 {
				atSlot[cur] = -1
			}
			atSlot[si] = h
			slotOf[h] = si
			usedToday[h] = true
		}
		// augment tries to fill slots[si] by moving a household that
		// is already on duty today to another slot it can serve,
		// recursively. This is the classic augmenting-path step of
		// bipartite matching: it only ever runs when the straight
		// greedy pick found no free household, and it guarantees a
		// slot is reported unassigned only when no valid assignment
		// of the day's slots exists at all.
		var augment func(si int, seenH, seenS []bool) bool
		augment = func(si int, seenH, seenS []bool) bool {
			order := append([]int(nil), slots[si].eligible...)
			sort.SliceStable(order, func(a, b int) bool {
				if counts[order[a]] != counts[order[b]] {
					return counts[order[a]] < counts[order[b]]
				}
				return order[a] < order[b]
			})
			for _, h := range order {
				if seenH[h] {
					continue
				}
				seenH[h] = true
				cur := slotOf[h]
				if cur == -1 {
					place(si, h)
					return true
				}
				if seenS[cur] {
					continue
				}
				seenS[cur] = true
				if augment(cur, seenH, seenS) {
					place(si, h)
					return true
				}
			}
			return false
		}
		for si, s := range slots {
			best := -1
			for _, i := range s.eligible {
				if usedToday[i] {
					continue
				}
				if best < 0 || counts[i] < counts[best] {
					best = i
				}
			}
			if best >= 0 {
				place(si, best)
				continue
			}
			seenH := make([]bool, len(p.Households))
			seenS := make([]bool, len(slots))
			seenS[si] = true
			augment(si, seenH, seenS)
		}
		// Final sweep: rearrangements won by later slots can open a
		// reassignment chain for a slot that failed earlier, so keep
		// retrying the unfilled ones until nothing improves. When no
		// chain helps any unfilled slot, the day's assignment is a
		// maximum matching — every unfilled slot is genuinely
		// unfillable.
		for improved := true; improved; {
			improved = false
			for si := range slots {
				if atSlot[si] != -1 {
					continue
				}
				seenH := make([]bool, len(p.Households))
				seenS := make([]bool, len(slots))
				seenS[si] = true
				if augment(si, seenH, seenS) {
					improved = true
				}
			}
		}
		// Emit the day's filled slots in the order the spots were
		// processed, report the genuinely unfillable ones, and count
		// one duty per household used. A household can serve at most
		// one slot a day, so deferring the count to here cannot
		// change any same-day pick.
		for si := range slots {
			h := atSlot[si]
			if h < 0 {
				s := slots[si]
				var reason string
				switch {
				case len(s.capable) == 0:
					reason = fmt.Sprintf("地点「%s」を担当できる世帯が登録されていません", s.spot)
				case len(s.eligible) == 0:
					reason = fmt.Sprintf("担当できる世帯がすべて%s曜不可のため割り当てできません", WeekdayJP(wd))
				default:
					reason = "担当できる世帯がすべて同日の他の地点に割り当て済みです"
				}
				unassigned = append(unassigned, Unassigned{Date: date, Spot: s.spot, Reason: reason})
				continue
			}
			assignments = append(assignments, Assignment{
				Date:      date,
				Spot:      slots[si].spot,
				Household: p.Households[h].Name,
			})
			counts[h]++
		}
	}
	if assignments == nil {
		assignments = []Assignment{}
	}
	if unassigned == nil {
		unassigned = []Unassigned{}
	}
	return assignments, unassigned, nil
}
