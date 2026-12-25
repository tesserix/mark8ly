package tax

import "testing"

// F191: settings save TaxJar mode as "test" or "live"; "test" must reach the
// sandbox, or a sandbox token is sent to the live API and every quote fails.
func TestNewTaxJarCalculator_ModeSelectsEndpoint(t *testing.T) {
	for mode, want := range map[string]string{
		"test":    taxjarSandboxURL,
		"sandbox": taxjarSandboxURL,
		"live":    taxjarLiveURL,
		"":        taxjarLiveURL,
	} {
		if got := NewTaxJarCalculator("k", mode).baseURL; got != want {
			t.Errorf("mode %q: baseURL %s, want %s", mode, got, want)
		}
	}
}
