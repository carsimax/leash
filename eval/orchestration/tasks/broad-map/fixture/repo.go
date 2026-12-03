package fixture

// Repo is the storage the handlers read from.
type Repo interface {
	All() ([]string, error)
}

// MemoryRepo is a Repo backed by a slice.
type MemoryRepo struct{ Items []string }

func (m MemoryRepo) All() ([]string, error) { return m.Items, nil }
