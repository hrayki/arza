package service

import (
	"cmp"
	"context"
	"math/bits"
	"slices"
	"strconv"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/store"
)

type PhotoDuplicateGroup struct {
	Reason string      `json:"reason"`
	Photos []PhotoItem `json:"photos"`
}

func (s *Service) ListPhotoDuplicates(ctx context.Context) ([]PhotoDuplicateGroup, error) {
	view, err := s.library.View(ctx)
	if err != nil {
		return nil, err
	}
	rootID, err := s.builtinRoot(ctx, domain.BuiltinPhotos)
	if err != nil {
		return nil, err
	}
	folders, err := view.FileFolders(ctx)
	if err != nil {
		return nil, err
	}
	prints, err := view.PhotoPrints(ctx, insideOf(rootID, folders))
	if err != nil {
		return nil, err
	}
	alike := alikePhotos(prints)
	var ids []uuid.UUID
	for _, group := range alike {
		for _, p := range group {
			ids = append(ids, p.ID)
		}
	}
	photos, err := view.PhotosOf(ctx, ids)
	if err != nil {
		return nil, err
	}
	groups := make([]PhotoDuplicateGroup, 0, len(alike))
	for _, group := range alike {
		out := PhotoDuplicateGroup{Reason: "exact"}
		for _, p := range group {
			if p.Hash == "" || p.Hash != group[0].Hash {
				out.Reason = "similar"
			}
			if photo, ok := photos[p.ID]; ok {
				out.Photos = append(out.Photos, toPhotoItem(photo, rootID))
			}
		}
		if len(out.Photos) < 2 {
			continue
		}
		slices.SortStableFunc(out.Photos, func(a, b PhotoItem) int {
			if a.Favourite != b.Favourite {
				if a.Favourite {
					return -1
				}
				return 1
			}
			return cmp.Or(cmp.Compare(b.Width*b.Height, a.Width*a.Height), cmp.Compare(a.TakenAt, b.TakenAt))
		})
		groups = append(groups, out)
	}
	slices.SortStableFunc(groups, func(a, b PhotoDuplicateGroup) int {
		return cmp.Or(cmp.Compare(a.Reason, b.Reason), cmp.Compare(len(b.Photos), len(a.Photos)))
	})
	return groups, nil
}

const (
	mostDifferentBits = 5
	printBands        = mostDifferentBits + 1
)

func alikePhotos(prints []store.PhotoPrint) [][]store.PhotoPrint {
	parent := make([]int, len(prints))
	for i := range parent {
		parent[i] = i
	}
	find := func(x int) int {
		for parent[x] != x {
			parent[x] = parent[parent[x]]
			x = parent[x]
		}
		return x
	}
	union := func(a, b int) {
		if a, b = find(a), find(b); a != b {
			parent[max(a, b)] = min(a, b)
		}
	}
	sameHash, sameLooks := map[string]int{}, map[uint64]int{}
	var looks []uint64
	for i, p := range prints {
		if first, seen := sameHash[p.Hash]; seen && p.Hash != "" {
			union(first, i)
		} else {
			sameHash[p.Hash] = i
		}
		look, err := strconv.ParseUint(p.Looks, 16, 64)
		if err != nil {
			continue
		}
		if first, seen := sameLooks[look]; seen {
			union(first, i)
			continue
		}
		sameLooks[look] = i
		looks = append(looks, look)
	}
	for band := range printBands {
		from, to := band*64/printBands, (band+1)*64/printBands
		mask := (uint64(1)<<(to-from) - 1) << from
		near := map[uint64][]uint64{}
		for _, look := range looks {
			for _, other := range near[look&mask] {
				if bits.OnesCount64(look^other) <= mostDifferentBits {
					union(sameLooks[look], sameLooks[other])
				}
			}
			near[look&mask] = append(near[look&mask], look)
		}
	}
	groups := map[int][]store.PhotoPrint{}
	var order []int
	for i, p := range prints {
		root := find(i)
		if groups[root] == nil {
			order = append(order, root)
		}
		groups[root] = append(groups[root], p)
	}
	var out [][]store.PhotoPrint
	for _, root := range order {
		if len(groups[root]) > 1 {
			out = append(out, groups[root])
		}
	}
	return out
}
