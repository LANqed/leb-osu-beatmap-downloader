package parser

import (
	"reflect"
	"testing"
)

func TestParseBeatmapRefs(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want []BeatmapRef
	}{
		{
			name: "command osu <id>",
			in:   "osu 4274117",
			want: []BeatmapRef{{Kind: KindBeatmap, BeatmapID: 4274117, AllowSetFallback: true, Raw: "osu 4274117"}},
		},
		{
			name: "command !osu <id> with surrounding text",
			in:   "主播试试这个 !osu 4274117 很好听",
			want: []BeatmapRef{{Kind: KindBeatmap, BeatmapID: 4274117, AllowSetFallback: true, Raw: "!osu 4274117"}},
		},
		{
			name: "short beatmap url without scheme",
			in:   "点歌 osu.ppy.sh/b/4274117",
			want: []BeatmapRef{{Kind: KindBeatmap, BeatmapID: 4274117, Raw: "osu.ppy.sh/b/4274117"}},
		},
		{
			name: "full beatmap url",
			in:   "https://osu.ppy.sh/beatmaps/4274117",
			want: []BeatmapRef{{Kind: KindBeatmap, BeatmapID: 4274117, Raw: "https://osu.ppy.sh/beatmaps/4274117"}},
		},
		{
			name: "beatmapsets url with mode and beatmap id",
			in:   "osu.ppy.sh/beatmapsets/2041750#osu/4274117",
			want: []BeatmapRef{{Kind: KindBeatmapset, BeatmapsetID: 2041750, BeatmapID: 4274117, Raw: "osu.ppy.sh/beatmapsets/2041750#osu/4274117"}},
		},
		{
			name: "short set url",
			in:   "https://osu.ppy.sh/s/2041750",
			want: []BeatmapRef{{Kind: KindBeatmapset, BeatmapsetID: 2041750, Raw: "https://osu.ppy.sh/s/2041750"}},
		},
		{
			name: "deduplicates repeated references",
			in:   "osu.ppy.sh/b/4274117 https://osu.ppy.sh/b/4274117",
			want: []BeatmapRef{{Kind: KindBeatmap, BeatmapID: 4274117, Raw: "osu.ppy.sh/b/4274117"}},
		},
		{
			name: "ignores unrelated chat",
			in:   "666666 osu太好玩了",
			want: nil,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ParseBeatmapRefs(tc.in)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("ParseBeatmapRefs(%q) = %#v, want %#v", tc.in, got, tc.want)
			}
		})
	}
}
