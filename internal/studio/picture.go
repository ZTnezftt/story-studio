package studio

// New shots have three editable fields. Plain visual is the alternative for
// unsplit legacy descriptions. Never attempt to infer cuts from punctuation.
func visualText(f M) string {
	if v := str(f, "visual"); v != "" {
		return v
	}
	return joinPicture(f)
}

func joinPicture(f M) string {
	return str(f, "start") + " → " + str(f, "action") + " → " + str(f, "end")
}

func shotParts(f M) (start, action, end string) {
	if v := str(f, "visual"); v != "" {
		x, _ := f["extra"].(M)
		if str(x, "start") == "" || str(x, "action") == "" || str(x, "end") == "" || joinPicture(x) != v {
			return "", v, ""
		}
		f = x
	}
	return str(f, "start"), str(f, "action"), str(f, "end")
}

// A previous Skill wrote both visual and extra.{start,action,end}.
// Lift the redundant triple only when it agrees with the old visual.
// When editing a split shot, patch the canonical fields directly.
func normalizeShot(f, before, patch M) {
	x, _ := f["extra"].(M)
	oldExtra, _ := before["extra"].(M)
	_, editingVisual := patch["visual"]
	split := f["start"] != nil || f["action"] != nil || f["end"] != nil
	if split && str(f, "visual") != "" {
		if !editingVisual && str(before, "visual") != "" {
			// A partial structured edit of an old shot can reuse verified parts.
			a, b, c := shotParts(before)
			if a != "" {
				for k, v := range (M{"start": a, "action": b, "end": c}) {
					if _, ok := patch[k]; !ok {
						f[k] = v
					}
				}
			}
			delete(f, "visual")
		} else {
			fail("INVALID_FORMAT", "分镜已有起幅、动作、落幅，请修改对应字段，不能同时写 visual。")
		}
	}
	if x["start"] == nil && x["action"] == nil && x["end"] == nil {
		return
	}
	// Never let inherited legacy parts override an explicit new picture.
	inherited := before != nil
	for _, k := range []string{"start", "action", "end"} {
		inherited = inherited && enc(x[k]) == enc(oldExtra[k])
	}
	replaced := inherited && (editingVisual || split)
	if !replaced {
		if split || str(x, "start") == "" || str(x, "action") == "" || str(x, "end") == "" || joinPicture(x) != str(f, "visual") {
			fail("INVALID_FORMAT", "旧稿画面与分段不一致，请保留一份画面。")
		}
		for _, key := range []string{"start", "action", "end"} {
			f[key] = x[key]
		}
		delete(f, "visual")
	}
	for _, key := range []string{"start", "action", "end"} {
		delete(x, key)
	}
	if len(x) == 0 {
		delete(f, "extra")
	}
}
