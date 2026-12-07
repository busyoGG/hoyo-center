package account

import (
	"fmt"
	"strconv"
)

// NoteEntry stores only explicit official progress, never inferred balances.
type NoteEntry struct {
	Label           string
	Value           string
	Current         *int64
	Max             *int64
	RecoverySeconds *int64
	Deadline        int64 // Explicit official challenge deadline, not a recovery prediction.
}

func parseNotes(biz string, d Object) ([]NoteEntry, error) {
	var out []NoteEntry
	add := func(label string, m Object, current, maximum, recovery string) {
		n, ok := exactAmount(m[current])
		if !ok {
			return
		}
		entry := NoteEntry{Label: label, Value: fmt.Sprint(n), Current: &n}
		if v, ok := exactAmount(m[maximum]); ok {
			entry.Max = &v
			entry.Value = fmt.Sprintf("%d / %d", n, v)
		}
		if v, ok := exactAmount(m[recovery]); recovery != "" && ok {
			entry.RecoverySeconds = &v
		}
		out = append(out, entry)
	}
	switch biz {
	case "bh3_cn":
		add("体力", d, "current_stamina", "max_stamina", "stamina_recover_time")
		add("每日使命", d, "current_train_score", "max_train_score", "")
		for _, spec := range []struct{ key, label string }{{"god_war", "往世乐土"}, {"greedy_endless", "量子奇点"}, {"battle_field", "记忆战场"}} {
			m := object(d[spec.key])
			if m != nil && m["is_open"] == true {
				before := len(out)
				add(spec.label, m, "cur_reward", "max_reward", "")
				if len(out) > before {
					end, _ := exactAmount(m["schedule_end"])
					out[len(out)-1].Deadline = end
				}
			}
		}
		if m := object(d["ultra_endless"]); m != nil && m["is_open"] == true {
			before := len(out)
			add("超弦空间", m, "challenge_score", "", "")
			if len(out) > before {
				end, _ := exactAmount(m["schedule_end"])
				out[len(out)-1].Deadline = end
			}
		}
	case "hk4e_cn":
		add("原粹树脂", d, "current_resin", "max_resin", "resin_recovery_time")
		add("每日委托", d, "finished_task_num", "total_task_num", "")
		add("洞天宝钱", d, "current_home_coin", "max_home_coin", "home_coin_recovery_time")
		add("周本减半次数剩余", d, "remain_resin_discount_num", "resin_discount_num_limit", "")
	case "hkrpg_cn":
		add("开拓力", d, "current_stamina", "max_stamina", "stamina_recover_time")
		add("后备开拓力", d, "current_reserve_stamina", "", "")
		add("每日实训", d, "current_train_score", "max_train_score", "")
		add("模拟宇宙积分", d, "current_rogue_score", "max_rogue_score", "")
		add("差分宇宙周奖励", d, "rogue_tourn_weekly_cur", "rogue_tourn_weekly_max", "")
		add("历战余响剩余", d, "weekly_cocoon_cnt", "weekly_cocoon_limit", "")
	case "nap_cn":
		energy := object(d["energy"])
		progress := object(energy["progress"])
		if progress == nil {
			progress = energy
		}
		add("电量", progress, "current", "max", "")
		if len(out) > 0 {
			if n, ok := exactAmount(energy["restore"]); ok {
				out[0].RecoverySeconds = &n
			}
		}
		add("每日活跃", object(d["vitality"]), "current", "max", "")
		if v, ok := d["card_sign"].(string); ok {
			switch v {
			case "CardSignDone":
				out = append(out, NoteEntry{Label: "刮刮卡", Value: "已完成"})
			case "CardSignNo":
				out = append(out, NoteEntry{Label: "刮刮卡", Value: "未完成"})
			}
		}
		if v := first(d, "video_store_state"); v != "" {
			states := map[string]string{"SaleStateDoing": "营业中", "SaleStateDone": "待领取", "SaleStateNo": "未营业"}
			if label := states[v]; label != "" {
				out = append(out, NoteEntry{Label: "录像店", Value: label})
			}
		}
	}
	if biz != "nap_cn" {
		if entries, ok := d["expeditions"].([]any); ok {
			finished := 0
			for _, entry := range entries {
				if first(object(entry), "status") == "Finished" {
					finished++
				}
			}
			out = append(out, NoteEntry{Label: "探索派遣", Value: fmt.Sprintf("%d 项完成 · %d 项进行中", finished, len(entries)-finished)})
		}
	}
	if len(out) == 0 {
		return nil, ErrSnapshot
	}
	return out, nil
}

func exactAmount(v any) (int64, bool) {
	n, e := strconv.ParseInt(text(v), 10, 64)
	return n, e == nil && n >= 0
}
func rewardQuantity(v Object) string {
	for _, key := range []string{"num", "count", "item_count", "item_num", "quantity"} {
		if n, ok := exactAmount(v[key]); ok {
			return fmt.Sprint(n)
		}
	}
	return ""
}
