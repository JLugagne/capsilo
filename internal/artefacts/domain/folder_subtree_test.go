package domain_test

import (
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/stretchr/testify/assert"
)

func TestFolderSubtree(t *testing.T) {
	now := time.Now()
	f := func(id string, parent *string) *domain.Folder {
		var p *domain.FolderID
		if parent != nil {
			p = new(domain.FolderID(*parent))
		}
		return domain.ReconstituteFolder(domain.FolderID(id), "u", p, id, now, now)
	}
	s := func(v string) *string { return &v }
	folders := []*domain.Folder{
		f("root", nil),
		f("a", s("root")),
		f("b", s("root")),
		f("a1", s("a")),
		f("other", nil),
		f("other-child", s("other")),
	}

	t.Run("parents come before children and siblings are excluded", func(t *testing.T) {
		got := domain.FolderSubtree(folders, "root")
		assert.ElementsMatch(t, []domain.FolderID{"root", "a", "b", "a1"}, got)
		assert.Equal(t, domain.FolderID("root"), got[0])
		idx := map[domain.FolderID]int{}
		for i, id := range got {
			idx[id] = i
		}
		assert.Less(t, idx["a"], idx["a1"])
	})

	t.Run("a leaf is its own subtree", func(t *testing.T) {
		assert.Equal(t, []domain.FolderID{"a1"}, domain.FolderSubtree(folders, "a1"))
	})

	t.Run("a cycle in the parent links terminates", func(t *testing.T) {
		cyclic := []*domain.Folder{f("x", s("y")), f("y", s("x"))}
		assert.ElementsMatch(t, []domain.FolderID{"x", "y"}, domain.FolderSubtree(cyclic, "x"))
	})
}
