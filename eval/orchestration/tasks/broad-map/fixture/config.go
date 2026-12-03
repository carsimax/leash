package fixture

// Config holds runtime settings.
type Config struct {
	Addr    string
	Verbose bool
}

// DefaultConfig returns the default settings.
func DefaultConfig() Config { return Config{Addr: ":8080"} }
