package publish

func mergeCredential(have, fresh map[string]string) map[string]string {
	out := make(map[string]string, len(have)+len(fresh))
	for k, v := range have {
		out[k] = v
	}
	for k, v := range fresh {
		if v == "" {
			delete(out, k)
			continue
		}
		out[k] = v
	}
	return out
}
