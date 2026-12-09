package parser

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

type RefKind string

const (
	KindBeatmap    RefKind = "beatmap"
	KindBeatmapset RefKind = "beatmapset"
)

type BeatmapRef struct {
	Kind             RefKind
	BeatmapID        int64
	BeatmapsetID     int64
	AllowSetFallback bool
	Raw              string
}

var (
	beatmapsetURLRe = regexp.MustCompile(`(?i)(?:https?://)?osu\.ppy\.sh/beatmapsets/(\d+)(?:#(?:osu|taiko|fruits|mania)/(\d+))?`)
	setShortURLRe   = regexp.MustCompile(`(?i)(?:https?://)?osu\.ppy\.sh/s/(\d+)`)
	beatmapURLRe    = regexp.MustCompile(`(?i)(?:https?://)?osu\.ppy\.sh/b(?:eatmaps)?/(\d+)`)
	commandRe       = regexp.MustCompile(`(?i)(?:^|[\s\x{3000}])(?:[!！/]?osu)[\s\x{3000}:：]+(\d{4,10})(?:$|[\s\x{3000}.,!?，。！？])`)
)

// ParseBeatmapRefs extracts osu! beatmap or beatmapset references from a chat message.
func ParseBeatmapRefs(text string) []BeatmapRef {
	var results []BeatmapRef
	seen := make(map[string]struct{})

	pushUnique := func(ref BeatmapRef) {
		var key string
		if ref.BeatmapsetID > 0 {
			key = fmt.Sprintf("s:%d", ref.BeatmapsetID)
		} else {
			key = fmt.Sprintf("b:%d", ref.BeatmapID)
		}
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		results = append(results, ref)
	}

	for _, m := range beatmapsetURLRe.FindAllStringSubmatch(text, -1) {
		sid, err := strconv.ParseInt(m[1], 10, 64)
		if err != nil || sid <= 0 {
			continue
		}
		var bid int64
		if len(m) > 2 && m[2] != "" {
			if parsed, err := strconv.ParseInt(m[2], 10, 64); err == nil && parsed > 0 {
				bid = parsed
			}
		}
		pushUnique(BeatmapRef{
			Kind:         KindBeatmapset,
			BeatmapsetID: sid,
			BeatmapID:    bid,
			Raw:          m[0],
		})
	}

	for _, m := range setShortURLRe.FindAllStringSubmatch(text, -1) {
		sid, err := strconv.ParseInt(m[1], 10, 64)
		if err != nil || sid <= 0 {
			continue
		}
		pushUnique(BeatmapRef{
			Kind:         KindBeatmapset,
			BeatmapsetID: sid,
			Raw:          m[0],
		})
	}

	for _, m := range beatmapURLRe.FindAllStringSubmatch(text, -1) {
		bid, err := strconv.ParseInt(m[1], 10, 64)
		if err != nil || bid <= 0 {
			continue
		}
		pushUnique(BeatmapRef{
			Kind:      KindBeatmap,
			BeatmapID: bid,
			Raw:       m[0],
		})
	}

	for _, m := range commandRe.FindAllStringSubmatch(text, -1) {
		id, err := strconv.ParseInt(m[1], 10, 64)
		if err != nil || id <= 0 {
			continue
		}
		pushUnique(BeatmapRef{
			Kind:             KindBeatmap,
			BeatmapID:        id,
			AllowSetFallback: true,
			Raw:              strings.TrimSpace(m[0]),
		})
	}

	return results
}
