package lib

import (
	"fmt"
	"testing"
)

func TestContainerLoopAllowsRemoval(t *testing.T) {
	for _, count := range []int{0, 1, 301, 1024} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			c := NewContainer()
			for i := 0; i < count; i++ {
				if err := c.Add(entryWithPrefix(t, fmt.Sprintf("AS%d", i), fmt.Sprintf("10.%d.%d.0/24", i/256, i%256))); err != nil {
					t.Fatal(err)
				}
			}
			seen := make(map[string]bool)
			for entry := range c.Loop() {
				if seen[entry.GetName()] {
					t.Fatalf("duplicate entry %s", entry.GetName())
				}
				seen[entry.GetName()] = true
				if err := c.Remove(entry, CaseRemoveEntry); err != nil {
					t.Fatal(err)
				}
			}
			if len(seen) != count || c.Len() != 0 {
				t.Fatalf("visited %d/%d entries; remaining=%d", len(seen), count, c.Len())
			}
		})
	}
}

func TestContainerLoopSnapshotsBeforeReturning(t *testing.T) {
	c := NewContainer()
	if err := c.Add(entryWithPrefix(t, "ORIGINAL", "192.0.2.0/24")); err != nil {
		t.Fatal(err)
	}
	entries := c.Loop()
	if err := c.Add(entryWithPrefix(t, "ADDED-LATER", "198.51.100.0/24")); err != nil {
		t.Fatal(err)
	}
	count := 0
	for entry := range entries {
		count++
		if entry.GetName() != "ORIGINAL" {
			t.Fatalf("unexpected entry in snapshot: %s", entry.GetName())
		}
	}
	if count != 1 {
		t.Fatalf("snapshot has %d entries, want 1", count)
	}
}

// Container.Add drops entries without any prefix, so test entries need one.
func entryWithPrefix(t *testing.T, name, cidr string) Entry {
	t.Helper()
	entry := NewEntry(name)
	if err := entry.AddPrefix(cidr); err != nil {
		t.Fatal(err)
	}
	return entry
}
